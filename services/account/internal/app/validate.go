package app

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]{2,}$`)

// normEmail lowercases and checks an email.
func normEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 || !emailRe.MatchString(s) {
		return "", invalid("bad_email", "Проверьте адрес почты")
	}
	return s, nil
}

// normPhone turns 8 (999) 123-45-67 or +7 999 ... into +79991234567.
// An empty phone stays empty when optional.
func normPhone(s string, optional bool) (string, error) {
	var d strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	digits := d.String()
	if digits == "" && optional {
		return "", nil
	}
	if len(digits) != 11 || (digits[0] != '7' && digits[0] != '8') {
		return "", invalid("bad_phone", "Телефон должен быть российским: 11 цифр")
	}
	return "+7" + digits[1:], nil
}

// normName trims a name and checks its length.
func normName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > 100 {
		return "", invalid("bad_name", "Укажите имя (до 100 символов)")
	}
	return s, nil
}

// checkPassword applies the same rules as the site: 8+ characters, a letter,
// a digit, no spaces. bcrypt uses only the first 72 bytes, so longer is refused.
func checkPassword(p string) error {
	var letter, digit bool
	for _, r := range p {
		switch {
		case unicode.IsSpace(r):
			return invalid("weak_password", "Пароль не должен содержать пробелов")
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if utf8.RuneCountInString(p) < 8 || len(p) > 72 || !letter || !digit {
		return invalid("weak_password", "Пароль: от 8 символов, буква и цифра, без пробелов")
	}
	return nil
}

// limit trims s and refuses it when longer than max characters.
func limit(s string, max int, field string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return "", invalid("too_long", "Слишком длинное поле: "+field)
	}
	return s, nil
}
