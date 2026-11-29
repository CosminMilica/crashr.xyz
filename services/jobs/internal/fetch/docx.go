package fetch

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"strings"
)

// docxMedia are the types a .docx is served as.
var docxMedia = []string{"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/octet-stream"}

// maxDocumentXML caps the document part read from a .docx, which is compressed.
const maxDocumentXML = 8 << 20

var errNoDocument = errors.New("the file holds no Word document")

// Announce reads the announcement a posturi.gov.ro job's page attaches, a .docx, into Page.Announcement, through the
// same pacing and failure guard as the pages. A job without one is left as it is: its page text is the announcement.
func (r *Reader) Announce(ctx context.Context, p *Posting) error {
	if p.Page.attachment == "" {
		return nil
	}
	target, err := url.Parse(p.Page.attachment)
	if err != nil {
		return fail(FetchFailed, err)
	}
	body, err := r.polite(ctx, &r.posturi, r.opts.PosturiPause, target, r.opts.MaxAPIBytes, docxMedia...)
	if err != nil {
		return err
	}
	text, err := docxText(body)
	if err != nil {
		return fail(NoJobData, err)
	}
	p.Page.Announcement = text
	return nil
}

// docxText is a Word document's text from its word/document.xml, a line per paragraph.
func docxText(body []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return "", err
	}
	for _, f := range archive.File {
		if f.Name == "word/document.xml" {
			part, err := f.Open()
			if err != nil {
				return "", err
			}
			defer part.Close()
			return documentText(io.LimitReader(part, maxDocumentXML))
		}
	}
	return "", errNoDocument
}

// documentText reads the runs' text (w:t), tabs as spaces, and breaks and paragraph ends as new lines.
func documentText(r io.Reader) (string, error) {
	decoder := xml.NewDecoder(r)
	var text strings.Builder
	inRun := false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inRun = true
			case "tab":
				text.WriteByte(' ')
			case "br", "cr":
				text.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inRun = false
			case "p":
				text.WriteByte('\n')
			}
		case xml.CharData:
			if inRun {
				text.Write(t)
			}
		}
	}
	lines := []string{}
	for _, line := range strings.Split(text.String(), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n"), nil
}
