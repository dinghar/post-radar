package notify

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/smtp"
	"sort"
	"time"

	"post-radar/sources"
)

//go:embed templates
var templateFS embed.FS

type EmailConfig struct {
	SMTPHost string
	SMTPPort int
	Username string
	Password string
	From     string
	To       string
}

type digestData struct {
	PostCount int
	Date      string
	Products  []productGroup
}

type productGroup struct {
	Name  string
	Posts []postView
}

type postView struct {
	sources.Post
	DisplayTitle string
}

func SendDigest(cfg EmailConfig, posts []sources.Post) error {
	if len(posts) == 0 {
		return nil
	}

	body, err := renderDigest(posts)
	if err != nil {
		return fmt.Errorf("rendering digest: %w", err)
	}

	return sendEmail(cfg, "Post Radar: New Matches Found", body)
}

func RenderDigestToString(posts []sources.Post) (string, error) {
	return renderDigest(posts)
}

func renderDigest(posts []sources.Post) (string, error) {
	// Group by product
	grouped := make(map[string][]postView)
	for _, p := range posts {
		pv := postView{Post: p, DisplayTitle: p.Title}
		if pv.DisplayTitle == "" {
			// Twitter posts have no title
			body := p.Body
			if len(body) > 80 {
				body = body[:80] + "..."
			}
			pv.DisplayTitle = body
		}
		grouped[p.ProductName] = append(grouped[p.ProductName], pv)
	}

	// Sort each group by relevance score desc
	var products []productGroup
	for name, pvs := range grouped {
		sort.Slice(pvs, func(i, j int) bool {
			return pvs[i].RelevanceScore > pvs[j].RelevanceScore
		})
		products = append(products, productGroup{Name: name, Posts: pvs})
	}
	sort.Slice(products, func(i, j int) bool {
		return products[i].Name < products[j].Name
	})

	tmpl, err := template.ParseFS(templateFS, "templates/digest.html")
	if err != nil {
		return "", fmt.Errorf("parsing template: %w", err)
	}

	data := digestData{
		PostCount: len(posts),
		Date:      time.Now().Format("January 2, 2006"),
		Products:  products,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("executing template: %w", err)
	}

	return buf.String(), nil
}

func sendEmail(cfg EmailConfig, subject, body string) error {
	headers := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n",
		cfg.From, cfg.To, subject)

	msg := []byte(headers + body)

	auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.SMTPHost)
	addr := fmt.Sprintf("%s:%d", cfg.SMTPHost, cfg.SMTPPort)

	return smtp.SendMail(addr, auth, cfg.From, []string{cfg.To}, msg)
}
