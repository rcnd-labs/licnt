package model

import (
	"log/slog"
	"time"
)

// Private 는 로그와 오류 문구에 드러나면 안 되는 값(IP 주소, User-Agent)이다.
// 원문이 필요하면 string 으로 바꿔 쓴다. 메모리에만 두고 저장하지 않는다.
type Private string

const redacted = "[redacted]"

func (Private) String() string       { return redacted }
func (Private) GoString() string     { return redacted }
func (Private) LogValue() slog.Value { return slog.StringValue(redacted) }

// Hit 은 검증과 분류를 마치고 플러시를 기다리는 히트이다. 방문 판정은 플러시할 때 한다.
type Hit struct {
	SiteID   string
	Path     string // 이벤트이면 이벤트 이름
	Event    bool
	At       time.Time
	Location *time.Location // 항목 집계의 날짜를 정하는 사이트 시간대

	IP        Private
	UserAgent Private

	Referrer string
	Browser  string
	OS       string
	Size     string
	Language string
	Campaign string
}

// Kind 는 항목 집계의 종류이다.
type Kind string

// 항목 집계의 종류.
const (
	KindReferrer Kind = "referrer"
	KindCampaign Kind = "campaign"
	KindBrowser  Kind = "browser"
	KindOS       Kind = "os"
	KindSize     Kind = "size"
	KindLanguage Kind = "language"
)

// ValueOther 는 사이트의 한 날짜·종류에서 서로 다른 값의 수가 상한에 닿은 뒤의 새 값을 합산하는 값이다.
const ValueOther = "(other)"

// DimKey 는 항목 집계의 키이다. Path 가 빈 값이면 사이트 전체이다.
type DimKey struct {
	SiteID string
	Kind   Kind
	Path   string
	Day    string // 사이트 시간대의 YYYY-MM-DD
	Value  string
}

// Salt 는 방문자 해시에 섞는 값이다.
type Salt struct {
	Value     []byte
	CreatedAt time.Time
}

// Visit 는 방문 판정에 쓰는 방문자 해시 하나이다. Path 가 빈 값이면 사이트 전체의 방문이다.
type Visit struct {
	SiteID    string
	Path      string
	IsEvent   bool
	Hash      []byte
	ExpiresAt time.Time
}
