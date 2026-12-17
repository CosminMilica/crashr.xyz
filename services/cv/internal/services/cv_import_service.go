package services

import (
	"context"

	"cv/internal/apperrors"
	"cv/internal/cvimport"
	"cv/internal/identity"
	"cv/internal/models"
)

// CvReader sorts a CV's text into the profile's sections; *writer.Writer is one.
type CvReader interface {
	ReadCV(ctx context.Context, text string) models.CvImport
}

// WithCvReader lets the service read uploaded CVs.
func (s *CvService) WithCvReader(reader CvReader) *CvService {
	s.cvReader = reader
	if s.asking == nil {
		s.asking = map[string]bool{}
	}
	return s
}

// ImportCV reads an uploaded CV, a PDF or a DOCX, and returns what it says for the profile; nothing is kept. One
// import runs at a time per person.
func (s *CvService) ImportCV(ctx context.Context, ident identity.IdentityContext, file []byte) (*models.CvImport, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	if len(file) > cvimport.MaxFile {
		return nil, invalid("file", cvimport.TooLarge)
	}
	text, err := cvimport.Text(file)
	if err != nil {
		return nil, invalid("file", cvimport.Describe(err))
	}
	if s.cvReader == nil {
		return &models.CvImport{Status: models.ImportFailed, Reason: models.RulesOff}, nil
	}
	key := "cv-import/" + ident.TenantID.String() + "/" + ident.Subject
	if !s.startAsking(key) {
		return nil, apperrors.New(apperrors.ConstraintViolation, "A CV is already being read: wait for it to finish")
	}
	defer s.forget(key)
	result := s.cvReader.ReadCV(ctx, text)
	return &result, nil
}
