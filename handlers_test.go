package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitForTaskDone(t *testing.T, srv *Server, taskID string) *Task {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		task := srv.getTask(taskID)
		if task != nil && (task.Status == "complete" || task.Status == "error") {
			return task
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("task %s timed out", taskID)
	return nil
}

func postJSON(t *testing.T, srv *Server, endpoint string, payload interface{}) (int, map[string]string) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)

	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

func TestFrontendAndSystemEndpoints(t *testing.T) {
	srv := NewServer(frontendFS, 0)

	// 1. Embedded index.html
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / returned %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Edeth", "Watermark Remover", "Audio Enhancer", "Compress Video", "Trim Media"} {
		if !strings.Contains(body, want) {
			t.Errorf("index.html missing %q", want)
		}
	}

	// 2. /api/drives
	req = httptest.NewRequest(http.MethodGet, "/api/drives", nil)
	rec = httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/drives returned %d", rec.Code)
	}

	// 3. /api/browse
	req = httptest.NewRequest(http.MethodGet, "/api/browse?path="+url.QueryEscape("."), nil)
	rec = httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/browse returned %d", rec.Code)
	}
}

func TestStreamAndDownloadEndpoints(t *testing.T) {
	srv := NewServer(frontendFS, 0)

	// Test /api/stream on .srm -> WAV on-the-fly
	srmPath := resolveSamplePath("wateraudio.srm")
	if _, err := os.Stat(srmPath); err == nil {
		req := httptest.NewRequest(http.MethodGet, "/api/stream?path="+url.QueryEscape(srmPath), nil)
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/stream .srm returned %d: %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "audio/wav") {
			t.Errorf("expected audio/wav Content-Type, got %q", ct)
		}
		b := rec.Body.Bytes()
		if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
			t.Errorf("invalid WAV header from .srm stream")
		}
	}

	// Test /api/download on valid file
	sampleMP3 := resolveSamplePath("AudioJungle watermark sound.mp3")
	if _, err := os.Stat(sampleMP3); err == nil {
		req := httptest.NewRequest(http.MethodGet, "/api/download?path="+url.QueryEscape(sampleMP3), nil)
		rec := httptest.NewRecorder()
		srv.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/download returned %d", rec.Code)
		}
		disp := rec.Header().Get("Content-Disposition")
		if !strings.Contains(disp, "attachment") {
			t.Errorf("expected Content-Disposition attachment, got %q", disp)
		}
		if rec.Body.Len() < 10000 {
			t.Errorf("downloaded file too small: %d", rec.Body.Len())
		}
	}

	// Test /api/download error cases
	reqMissing := httptest.NewRequest(http.MethodGet, "/api/download?path=nonexistent_file_12345.mp3", nil)
	recMissing := httptest.NewRecorder()
	srv.mux.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Errorf("expected 404 for missing download file, got %d", recMissing.Code)
	}

	reqDir := httptest.NewRequest(http.MethodGet, "/api/download?path=.", nil)
	recDir := httptest.NewRecorder()
	srv.mux.ServeHTTP(recDir, reqDir)
	if recDir.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for directory download, got %d", recDir.Code)
	}
}

func TestAudioEnhanceAndTrim(t *testing.T) {
	srv := NewServer(frontendFS, 0)
	inMP3 := resolveSamplePath("AudioJungle watermark sound.mp3")
	if _, err := os.Stat(inMP3); os.IsNotExist(err) {
		t.Skip("sample mp3 not found")
	}

	tmpDir := t.TempDir()

	// 1. Audio Enhance (AI RNNoise Neural Denoise + Loudnorm)
	enhOut := filepath.Join(tmpDir, "enhanced.mp3")
	code, resp := postJSON(t, srv, "/api/audio/enhance", map[string]string{
		"inputFile":     inMP3,
		"outputFile":    enhOut,
		"denoiseMode":   "ai",
		"normalizeMode": "streaming",
	})
	if code != http.StatusOK || resp["taskId"] == "" {
		t.Fatalf("POST /api/audio/enhance failed (%d): %v", code, resp)
	}
	task := waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("enhance task failed: %s", task.Message)
	}
	if stat, err := os.Stat(enhOut); err != nil || stat.Size() < 5000 {
		t.Fatalf("enhanced output invalid: err=%v", err)
	}

	// 2. Trim
	trimOut := filepath.Join(tmpDir, "trimmed.mp3")
	code, resp = postJSON(t, srv, "/api/trim", map[string]string{
		"inputFile":  inMP3,
		"outputFile": trimOut,
		"startTime":  "00:00:00",
		"endTime":    "00:00:01",
	})
	if code != http.StatusOK || resp["taskId"] == "" {
		t.Fatalf("POST /api/trim failed (%d): %v", code, resp)
	}
	task = waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("trim task failed: %s", task.Message)
	}
	if stat, err := os.Stat(trimOut); err != nil || stat.Size() < 1000 {
		t.Fatalf("trimmed output invalid: err=%v", err)
	}
}

func TestVideoPipelineEndpoints(t *testing.T) {
	srv := NewServer(frontendFS, 0)
	tmpDir := t.TempDir()

	// Generate a synthetic 2s test video using FFmpeg
	testVid := filepath.Join(tmpDir, "test_input.mp4")
	ffmpeg := findFFmpeg()
	cmd := exec.Command(ffmpeg,
		"-v", "error",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=640x360:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-y", testVid,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate synthetic test video: %v (%s)", err, string(out))
	}

	// 1. /api/media-info
	req := httptest.NewRequest(http.MethodGet, "/api/media-info?path="+url.QueryEscape(testVid), nil)
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/media-info failed: %d", rec.Code)
	}
	var info MediaInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil || info.Duration < 1.5 {
		t.Fatalf("invalid media info: %+v (err=%v)", info, err)
	}

	// 2. /api/video/compress
	compOut := filepath.Join(tmpDir, "compressed.mp4")
	code, resp := postJSON(t, srv, "/api/video/compress", map[string]interface{}{
		"videoFile":  testVid,
		"outputFile": compOut,
		"preset":     "discord25",
		"resolution": "480p",
		"codec":      "h264",
	})
	if code != http.StatusOK {
		t.Fatalf("POST /api/video/compress failed (%d): %v", code, resp)
	}
	task := waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("compress task failed: %s", task.Message)
	}
	if stat, err := os.Stat(compOut); err != nil || stat.Size() < 1000 {
		t.Fatalf("compressed output invalid: err=%v", err)
	}

	// 3. /api/audio/extract
	extOut := filepath.Join(tmpDir, "extracted.mp3")
	code, resp = postJSON(t, srv, "/api/audio/extract", map[string]string{
		"videoFile":  testVid,
		"outputFile": extOut,
		"format":     "mp3",
	})
	if code != http.StatusOK {
		t.Fatalf("POST /api/audio/extract failed (%d): %v", code, resp)
	}
	task = waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("extract task failed: %s", task.Message)
	}
	if stat, err := os.Stat(extOut); err != nil || stat.Size() < 1000 {
		t.Fatalf("extracted audio invalid: err=%v", err)
	}

	// 4. /api/audio/merge
	mergeOut := filepath.Join(tmpDir, "merged.mp4")
	code, resp = postJSON(t, srv, "/api/audio/merge", map[string]interface{}{
		"videoFile":  testVid,
		"audioFile":  extOut,
		"outputFile": mergeOut,
		"loop":       true,
		"startAt":    0,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /api/audio/merge failed (%d): %v", code, resp)
	}
	task = waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("merge task failed: %s", task.Message)
	}
	if stat, err := os.Stat(mergeOut); err != nil || stat.Size() < 1000 {
		t.Fatalf("merged video invalid: err=%v", err)
	}

	// 5. /api/subtitle/add (softsub)
	srtFile := filepath.Join(tmpDir, "test.srt")
	_ = os.WriteFile(srtFile, []byte("1\n00:00:00,000 --> 00:00:01,500\nHello Edeth!\n"), 0644)
	subOut := filepath.Join(tmpDir, "subtitled.mp4")
	code, resp = postJSON(t, srv, "/api/subtitle/add", map[string]interface{}{
		"videoFile":    testVid,
		"subtitleFile": srtFile,
		"outputFile":   subOut,
		"burnIn":       false,
	})
	if code != http.StatusOK {
		t.Fatalf("POST /api/subtitle/add failed (%d): %v", code, resp)
	}
	task = waitForTaskDone(t, srv, resp["taskId"])
	if task.Status != "complete" {
		t.Fatalf("subtitle task failed: %s", task.Message)
	}
	if stat, err := os.Stat(subOut); err != nil || stat.Size() < 1000 {
		t.Fatalf("subtitled video invalid: err=%v", err)
	}
}


func TestUploadAndSSEProgress(t *testing.T) {
	srv := NewServer(frontendFS, 0)

	// 1. Test streaming multipart /api/upload
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "sample.txt")
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	_, _ = io.WriteString(part, "edeth-upload-payload")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/upload returned %d: %s", rec.Code, rec.Body.String())
	}
	var upResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &upResp); err != nil {
		t.Fatalf("invalid upload response: %v", err)
	}
	uploadedPath, _ := upResp["filePath"].(string)
	if uploadedPath == "" {
		t.Fatalf("missing filePath in upload response")
	}
	defer os.Remove(uploadedPath)

	// 2. Test SSE /api/progress/{taskId}
	task := srv.createTask()
	go func() {
		sendTaskLog(task, 50, "processing", "Working...", "ffmpeg line 1")
		completeTask(task, "out.mp3")
	}()

	sseReq := httptest.NewRequest(http.MethodGet, "/api/progress/"+task.ID, nil)
	sseRec := httptest.NewRecorder()
	srv.mux.ServeHTTP(sseRec, sseReq)
	if sseRec.Code != http.StatusOK {
		t.Fatalf("GET /api/progress returned %d", sseRec.Code)
	}
	if ct := sseRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Errorf("expected text/event-stream, got %q", ct)
	}
	sseBody := sseRec.Body.String()
	if !strings.Contains(sseBody, `"status":"complete"`) || !strings.Contains(sseBody, `"ffmpeg line 1"`) {
		t.Errorf("unexpected SSE body: %s", sseBody)
	}
}
