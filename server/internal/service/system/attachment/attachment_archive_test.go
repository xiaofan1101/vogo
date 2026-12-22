package attachment

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// 打包下载用原文件名，同名文件追加序号，名称里的目录一律去掉。
func TestAttachmentArchiveKeepsNamesUniqueAndFlat(t *testing.T) {
	targets := []AttachmentSignTarget{
		{ID: 1, Name: "report.pdf", Size: 3},
		{ID: 2, Name: "report.pdf", Size: 3},
		{ID: 3, Name: "../../etc/notes.txt", Size: 5},
	}
	contents := map[int64]string{1: "one", 2: "two", 3: "three"}
	var buffer bytes.Buffer
	err := writeAttachmentArchive(&buffer, targets, func(target AttachmentSignTarget) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(contents[target.ID])), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, file := range reader.File {
		stream, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(stream)
		got[file.Name] = string(data)
	}
	want := map[string]string{"report.pdf": "one", "report (2).pdf": "two", "notes.txt": "three"}
	if len(got) != len(want) {
		t.Fatalf("archive must hold every file once, got %v", got)
	}
	for name, content := range want {
		if got[name] != content {
			t.Fatalf("archive entry %q must contain %q, got %v", name, content, got)
		}
	}
}

// 读到的字节数与登记的大小不一致时中止打包，不能悄悄给出残缺文件。
func TestAttachmentArchiveRejectsTruncatedObjects(t *testing.T) {
	targets := []AttachmentSignTarget{{ID: 1, Name: "a.txt", Size: 10}}
	err := writeAttachmentArchive(io.Discard, targets, func(AttachmentSignTarget) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("short")), nil
	})
	if err == nil {
		t.Fatal("a truncated object must fail the archive")
	}
}
