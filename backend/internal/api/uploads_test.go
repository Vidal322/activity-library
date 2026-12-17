package api

import (
	"bytes"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var pngBytes = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 64)...)

var uploadTestPool *pgxpool.Pool

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return uploadTestPool
}

func newUploadServer(t *testing.T, maxBytes int64) (string, string) {
	t.Helper()

	cfg := testConfig()
	cfg.Upload.Dir = filepath.Join(t.TempDir(), "up")
	cfg.Upload.MaxBytes = maxBytes
	srv, pool := newTestServerWithConfig(t, cfg)
	seedSession(t, pool)
	uploadTestPool = pool

	return srv.URL, cfg.Upload.Dir
}

func postUpload(t *testing.T, baseURL, field, filename string, content []byte, authed bool) (int, []byte) {
	t.Helper()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="`+field+`"; filename="`+filename+`"`)
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	mw.Close()

	req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/uploads", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if authed {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: testSessionToken})
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)

	return res.StatusCode, raw
}

func TestUploadRequiresAuth(t *testing.T) {
	baseURL, _ := newUploadServer(t, 1<<20)

	status, _ := postUpload(t, baseURL, "file", "a.png", pngBytes, false)
	if status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", status)
	}
}

func TestUploadRejectsATextFileNamedAsAnImage(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)

	status, raw := postUpload(t, baseURL, "file", "evil.jpg", []byte("just some text, not an image"), true)
	if status != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415 — body %s", status, raw)
	}
	assertErrorMessage(t, raw, msgUploadType)

	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("%d files stored, want none", len(entries))
	}
}

func TestUploadRejectsAMissingFileField(t *testing.T) {
	baseURL, _ := newUploadServer(t, 1<<20)

	status, _ := postUpload(t, baseURL, "other", "a.png", pngBytes, true)
	if status != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", status)
	}
}

func TestUploadEnforcesTheSizeLimit(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1000)

	big := append([]byte(nil), pngBytes...)
	big = append(big, make([]byte, 2000)...)

	status, raw := postUpload(t, baseURL, "file", "big.png", big, true)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 — body %s", status, raw)
	}

	huge := append([]byte(nil), pngBytes...)
	huge = append(huge, make([]byte, 200000)...)
	status, _ = postUpload(t, baseURL, "file", "huge.png", huge, true)
	if status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body status = %d, want 413", status)
	}

	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("%d files stored, want none", len(entries))
	}
}

func TestUploadStoresAndServesAnImage(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)

	status, raw := postUpload(t, baseURL, "file", "../../photo.jpg", pngBytes, true)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want 201 — body %s", status, raw)
	}

	var got uploadResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("could not decode %s: %v", raw, err)
	}
	if !strings.HasPrefix(got.URL, "/uploads/") || !strings.HasSuffix(got.URL, ".png") {
		t.Fatalf("url = %q, want /uploads/<name>.png from the sniffed type", got.URL)
	}

	if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(got.URL, "/uploads/"))); err != nil {
		t.Fatalf("file not stored: %v", err)
	}

	res, err := http.Get(baseURL + got.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	served, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusOK || !bytes.Equal(served, pngBytes) {
		t.Fatalf("serve status = %d, body matches = %v", res.StatusCode, bytes.Equal(served, pngBytes))
	}
	if ct := res.Header.Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if v := res.Header.Get("X-Content-Type-Options"); v != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", v)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age=31536000") {
		t.Errorf("Cache-Control = %q, want a long max-age", cc)
	}
}

func TestServeUploadRefusesListingAndTraversal(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)

	for _, path := range []string{"/uploads/", "/uploads", "/uploads/notes.txt", "/uploads/..%2f..%2fetc%2fpasswd", "/uploads/" + strings.Repeat("0", 32) + ".png"} {
		res, err := http.Get(baseURL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, res.StatusCode)
		}
	}
}

func TestDeleteGameRemovesItsUploadsUnlessAnotherGameUsesThem(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)
	ctx := testContext(t)

	pool := testPool(t)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID); err != nil {
		t.Fatal(err)
	}

	_, raw := postUpload(t, baseURL, "file", "a.png", pngBytes, true)
	var cover uploadResponse
	json.Unmarshal(raw, &cover)
	_, raw = postUpload(t, baseURL, "file", "b.png", pngBytes, true)
	var shared uploadResponse
	json.Unmarshal(raw, &shared)

	insertAuthor(t, ctx, pool, testAuthorID)
	for id, img := range map[string]string{testGamePublishedNewer: cover.URL, testGamePublishedOlder: shared.URL, testGameDraft: shared.URL} {
		insertGame(t, ctx, pool, testGame{
			ID: id, Title: id, Image: ptr(img), PublishState: "published",
			MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(10)),
			DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		})
	}
	insertBlock(t, ctx, pool, testGamePublishedNewer, gameBlock{
		ID: testBlockSteps, Type: "image", Content: shared.URL, Position: 0,
	})

	for _, id := range []string{testGamePublishedNewer, testGamePublishedOlder} {
		status, raw := send(t, http.MethodDelete, baseURL+"/v1/games/"+id, ``, true)
		if status != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 — body %s", status, raw)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(cover.URL, "/uploads/"))); !os.IsNotExist(err) {
		t.Errorf("the deleted game's cover is still on disk (err %v)", err)
	}
	if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(shared.URL, "/uploads/"))); err != nil {
		t.Errorf("an image another game still uses was removed: %v", err)
	}
}

func TestDeleteGameIgnoresImagesOutsideTheUploadDir(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)
	ctx := testContext(t)
	pool := testPool(t)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID); err != nil {
		t.Fatal(err)
	}

	outside := filepath.Join(filepath.Dir(dir), "x")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	insertAuthor(t, ctx, pool, testAuthorID)
	for id, img := range map[string]string{testGamePublishedNewer: "/uploads/../x", testGamePublishedOlder: "https://example.com/a.jpg"} {
		insertGame(t, ctx, pool, testGame{
			ID: id, Title: id, Image: ptr(img), PublishState: "published",
			MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(10)),
			DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		})
	}

	for _, id := range []string{testGamePublishedNewer, testGamePublishedOlder} {
		status, raw := send(t, http.MethodDelete, baseURL+"/v1/games/"+id, ``, true)
		if status != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 — body %s", status, raw)
		}
	}

	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside the upload dir was touched: %v", err)
	}
}

func TestDeleteGameKeepsAnImageBlockAnotherGameStillUses(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)
	ctx := testContext(t)
	pool := testPool(t)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID); err != nil {
		t.Fatal(err)
	}

	_, raw := postUpload(t, baseURL, "file", "a.png", pngBytes, true)
	var shared uploadResponse
	json.Unmarshal(raw, &shared)

	insertAuthor(t, ctx, pool, testAuthorID)
	for _, id := range []string{testGamePublishedNewer, testGamePublishedOlder} {
		insertGame(t, ctx, pool, testGame{
			ID: id, Title: id, PublishState: "published",
			MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(10)),
			DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
		})
	}
	insertBlock(t, ctx, pool, testGamePublishedNewer, gameBlock{
		ID: testBlockSteps, Type: "image", Content: shared.URL, Position: 0,
	})
	insertBlock(t, ctx, pool, testGamePublishedOlder, gameBlock{
		ID: testBlockIntro, Type: "image", Content: shared.URL, Position: 0,
	})

	path := filepath.Join(dir, strings.TrimPrefix(shared.URL, "/uploads/"))

	status, raw := send(t, http.MethodDelete, baseURL+"/v1/games/"+testGamePublishedNewer, ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("a shared image block's file was removed: %v", err)
	}

	status, raw = send(t, http.MethodDelete, baseURL+"/v1/games/"+testGamePublishedOlder, ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the last user's delete left the file (err %v)", err)
	}
}

func TestDeleteGameWithVariationsRemovesTheVariationsFiles(t *testing.T) {
	baseURL, dir := newUploadServer(t, 1<<20)
	ctx := testContext(t)
	pool := testPool(t)
	if _, err := pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, testSessionUserID); err != nil {
		t.Fatal(err)
	}

	_, raw := postUpload(t, baseURL, "file", "a.png", pngBytes, true)
	var cover uploadResponse
	json.Unmarshal(raw, &cover)
	_, raw = postUpload(t, baseURL, "file", "b.png", pngBytes, true)
	var inBlock uploadResponse
	json.Unmarshal(raw, &inBlock)

	insertAuthor(t, ctx, pool, testAuthorID)
	insertGame(t, ctx, pool, testGame{
		ID: testGamePublishedNewer, Title: "Original", PublishState: "published",
		MinParticipants: ptr(int32(4)), MaxParticipants: ptr(int32(10)),
		DurationMin: ptr(int32(10)), DurationMax: ptr(int32(20)),
	})
	insertGame(t, ctx, pool, testGame{
		ID: testGameVariant, Title: "Variation", Image: ptr(cover.URL), PublishState: "published",
		OriginalID: ptr(testGamePublishedNewer),
	})
	insertBlock(t, ctx, pool, testGameVariant, gameBlock{
		ID: testBlockSteps, Type: "image", Content: inBlock.URL, Position: 0,
	})

	status, raw := send(t, http.MethodDelete,
		baseURL+"/v1/games/"+testGamePublishedNewer+"?with_variations=true", ``, true)
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 — body %s", status, raw)
	}

	for _, u := range []string{cover.URL, inBlock.URL} {
		if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(u, "/uploads/"))); !os.IsNotExist(err) {
			t.Errorf("%s is still on disk (err %v)", u, err)
		}
	}
}
