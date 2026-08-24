package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
	"time"
)

type Template struct {
	Name, Subject, Body string
	UpdatedAt           time.Time
}
type TemplateStore struct{ items map[string]Template }

func NewTemplateStore() *TemplateStore {
	return &TemplateStore{items: map[string]Template{}}
}
func (s *TemplateStore) Put(name, subject, body string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(subject) == "" || strings.TrimSpace(body) == "" {
		return fmt.Errorf("template fields are required")
	}
	if _, err := template.New(name).Parse(body); err != nil {
		return fmt.Errorf("parse template: %w", err)
	}
	s.items[name] = Template{Name: name, Subject: subject, Body: body, UpdatedAt: time.Now().UTC()}
	return nil
}
func (s *TemplateStore) Get(name string) (Template, bool) { item, ok := s.items[name]; return item, ok }
func (s *TemplateStore) Render(ctx context.Context, name string, data any) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	item, ok := s.items[name]
	if !ok {
		return "", fmt.Errorf("template %s not found", name)
	}
	parsed, err := template.New(name).Parse(item.Body)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := parsed.Execute(&out, data); err != nil {
		return "", err
	}
	return out.String(), nil
}
func (s *TemplateStore) RenderJSON(ctx context.Context, name string, data any) ([]byte, error) {
	body, err := s.Render(ctx, name, data)
	if err != nil {
		return nil, err
	}
	value := map[string]string{"template": name, "body": body}
	return json.Marshal(value)
}
func (s *TemplateStore) Names() []string {
	result := make([]string, 0, len(s.items))
	for name := range s.items {
		result = append(result, name)
	}
	return result
}
