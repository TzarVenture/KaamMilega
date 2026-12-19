package notification

import "fmt"

// StaffNoticeParams is an email to a member of the admin team: an invite to join, or a security
// alert to Super admin. Rows are shown as a small table; the button is left out when CTAURL is "".
type StaffNoticeParams struct {
	ToEmail  string
	Name     string
	Subject  string
	Intro    string
	Rows     [][2]string
	CTAURL   string
	CTALabel string
	Note     string
}

func (m *smtpMailer) SendStaffNotice(p StaffNoticeParams) error {
	if p.Name == "" {
		p.Name = "there"
	}
	rows := make([]tableRow, len(p.Rows))
	for i, r := range p.Rows {
		rows[i] = tableRow{Label: r[0], Value: r[1]}
	}
	body, err := renderTemplate(m.templates, "staff_notice", templateData{
		RecipientName: p.Name,
		Intro:         p.Intro,
		Rows:          rows,
		CTAURL:        p.CTAURL,
		CTALabel:      p.CTALabel,
		Note:          p.Note,
		Internal:      true,
	})
	if err != nil {
		return fmt.Errorf("notification: render staff notice: %w", err)
	}
	return m.SendRaw(p.ToEmail, p.Subject, body)
}

const staffNoticeTmpl = `
{{define "content"}}
{{template "greeting" .}}
<p style="margin:0 0 12px;color:#374151;font-size:15px;line-height:1.65;">{{.Intro}}</p>
{{template "detail_table" .}}
{{template "cta_button" .}}
{{if .Note}}<p style="margin:20px 0 0;color:#6B7280;font-size:13px;line-height:1.6;">{{.Note}}</p>{{end}}
{{end}}
`
