package siteicons

const Default = "/static/img/default-website-icon.svg"

func Display(kind int, icon string) string {
	if kind == 0 && icon == "" {
		return Default
	}
	return icon
}
