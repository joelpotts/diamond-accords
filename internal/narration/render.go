package narration

// render executes a line into the narrator's reused buffer. data is passed
// by pointer: text/template follows it, and the struct isn't copied into
// an interface on every event.
func (n *Narrator) render(line *Line, data *TemplateData) (string, error) {
	n.buf.Reset()
	if err := line.tmpl.Execute(&n.buf, data); err != nil {
		return "", err
	}
	return n.buf.String(), nil
}
