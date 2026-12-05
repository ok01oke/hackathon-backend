package items

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var requestIDFormat = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

type createInput struct {
	RequestID   string  `json:"client_request_id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	PriceYen    uint32  `json:"price_yen"`
	ImageURL    *string `json:"image_url"`
}

func (in *createInput) normalizeAndValidate() map[string]string {
	fields := make(map[string]string)
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if !requestIDFormat.MatchString(in.RequestID) {
		fields["client_request_id"] = "小文字のUUIDv4を指定してください"
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 100 {
		fields["title"] = "商品名は1〜100文字で入力してください"
	}
	if in.Description == "" || utf8.RuneCountInString(in.Description) > 2000 {
		fields["description"] = "説明は1〜2,000文字で入力してください"
	}
	if in.PriceYen == 0 {
		fields["price_yen"] = "価格は1円以上で入力してください"
	}
	if in.ImageURL != nil {
		value := *in.ImageURL
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || strings.ContainsAny(value, " \t\r\n") || utf8.RuneCountInString(value) > 2048 {
			fields["image_url"] = "2,048文字以内のHTTPS URLを入力してください"
		}
	}
	return fields
}
