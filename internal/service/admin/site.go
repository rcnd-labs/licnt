// Package admin 은 사이트를 관리한다. 입력을 검증하고 식별자를 발급한다.
package admin

import (
	"context"
	"crypto/rand"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rcnd-labs/rcnd-common/clocks"

	"github.com/gtcheols/rcnd-licnt/internal/base/model"
	"github.com/gtcheols/rcnd-licnt/internal/repository/store"
)

// 입력 상한과 기본값.
const (
	MaxNameRunes         = 100
	MaxDomainBytes       = 253
	MaxRetentionDays     = 3650
	MaxExcludedIPs       = 50
	DefaultRetentionDays = 730
)

// Repo 는 사이트를 읽고 쓴다.
type Repo interface {
	Read(ctx context.Context, fn func(ctx context.Context, rd store.Reader) error) error
	Write(ctx context.Context, fn func(ctx context.Context, tx store.Tx) error) error
}

// SiteCache 는 사이트를 바꾼 뒤 비울 캐시이다. *hit.Recorder 가 구현한다.
type SiteCache interface {
	ForgetSites()
}

// Options 는 Service 의 설정이다. 0 은 기본값이다.
type Options struct {
	DefaultRetentionDays int
	Clock                clocks.Clock
}

// Service 는 사이트 관리이다.
type Service struct {
	repo  Repo
	cache SiteCache
	opts  Options
}

// New 는 Service 를 만든다.
func New(repo Repo, cache SiteCache, opts Options) *Service {
	if opts.DefaultRetentionDays <= 0 {
		opts.DefaultRetentionDays = DefaultRetentionDays
	}
	if opts.Clock == nil {
		opts.Clock = clocks.SystemClock()
	}
	return &Service{repo: repo, cache: cache, opts: opts}
}

// SiteInput 은 사이트의 설정 값이다. nil 은 "바꾸지 않음"(만들 때는 기본값)이다.
type SiteInput struct {
	Name           *string
	Domain         *string
	Timezone       *string
	RetentionDays  *int
	CounterEnabled *bool

	RestrictDomain   *bool
	ExcludeLocalhost *bool
	ExcludedIPs      *[]string // CIDR 또는 주소 하나. 빈 목록은 모두 지운다
}

func badRequest(msg string) error { return model.NewError(model.CodeBadRequest, msg, nil) }

// apply 는 입력을 검증해 site 에 반영한다.
func (in SiteInput) apply(site *model.Site) error {
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxNameRunes {
			return badRequest("name must be 1..100 characters")
		}
		site.Name = name
	}
	if in.Domain != nil {
		domain, ok := hostName(*in.Domain)
		if !ok {
			return badRequest("domain must be a host name such as blog.example.com (use punycode for non-ascii)")
		}
		site.Domain = domain
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if _, err := time.LoadLocation(tz); err != nil || tz == "" || tz == "Local" {
			return badRequest("timezone must be an IANA name such as Asia/Seoul")
		}
		site.Timezone = tz
	}
	if in.RetentionDays != nil {
		if *in.RetentionDays < 1 || *in.RetentionDays > MaxRetentionDays {
			return badRequest("retention_days must be 1..3650")
		}
		site.RetentionDays = *in.RetentionDays
	}
	if in.CounterEnabled != nil {
		site.CounterEnabled = *in.CounterEnabled
	}
	if in.RestrictDomain != nil {
		site.RestrictDomain = *in.RestrictDomain
	}
	if in.ExcludeLocalhost != nil {
		site.ExcludeLocalhost = *in.ExcludeLocalhost
	}
	if in.ExcludedIPs != nil {
		prefixes, err := ipPrefixes(*in.ExcludedIPs)
		if err != nil {
			return err
		}
		site.ExcludedIPs = prefixes
	}
	return nil
}

// ipPrefixes 는 제외할 IP 대역을 CIDR 표기로 바꾼다. 주소 하나는 그 주소만의 대역이 되고, 빈 줄과 중복은 뺀다.
func ipPrefixes(raw []string) ([]string, error) {
	out := []string{}
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			addr, addrErr := netip.ParseAddr(s)
			if addrErr != nil || addr.Zone() != "" {
				return nil, badRequest("excluded_ips must be CIDR such as 203.0.113.0/24")
			}
			addr = addr.Unmap()
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p.Addr().Is4In6() {
			return nil, badRequest("excluded_ips must use the IPv4 form for IPv4 addresses")
		}
		if c := p.Masked().String(); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if len(out) > MaxExcludedIPs {
		return nil, badRequest("excluded_ips has too many entries")
	}
	return out, nil
}

// hostName 은 도메인(필요하면 :포트 포함)을 소문자로 돌려준다. 주소 전체나 경로가 있으면 거부한다.
func hostName(raw string) (string, bool) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if d == "" || len(d) > MaxDomainBytes {
		return "", false
	}
	for _, r := range d {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune(".-:[]", r)) {
			return "", false
		}
	}
	u, err := url.Parse("http://" + d)
	if err != nil || u.Host != d || u.Hostname() == "" {
		return "", false
	}
	return d, true
}

const (
	idAlphabet = "abcdefghijklmnopqrstuvwxyz234567" // 32자라서 바이트를 나머지로 골라도 치우치지 않는다
	siteIDLen  = 16
	codeLen    = 10
)

func randomID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read 는 실패하지 않는다
	for i, v := range b {
		b[i] = idAlphabet[int(v)%len(idAlphabet)]
	}
	return string(b)
}

// Sites 는 모든 사이트를 만든 순서로 돌려준다.
func (s *Service) Sites(ctx context.Context) (out []model.Site, err error) {
	err = s.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		out, err = rd.SelectSites(ctx)
		return err
	})
	return out, err
}

// Site 는 사이트 하나를 돌려준다.
func (s *Service) Site(ctx context.Context, siteID string) (out model.Site, err error) {
	err = s.repo.Read(ctx, func(ctx context.Context, rd store.Reader) error {
		out, err = rd.GetSite(ctx, siteID)
		return err
	})
	return out, err
}

// write 는 쓰기를 하고 캐시를 비운다. 복제에 실패해도 로컬에는 반영됐으므로 항상 비운다.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx store.Tx) error) error {
	defer s.cache.ForgetSites()
	return s.repo.Write(ctx, fn)
}

// Create 는 사이트를 만든다. 이름, 도메인, 시간대는 필수이다.
func (s *Service) Create(ctx context.Context, in SiteInput) (model.Site, error) {
	if in.Name == nil || in.Domain == nil || in.Timezone == nil {
		return model.Site{}, badRequest("name, domain and timezone are required")
	}
	site := model.Site{
		SiteID: randomID(siteIDLen), SiteCode: randomID(codeLen), RetentionDays: s.opts.DefaultRetentionDays,
		CreatedAt: s.opts.Clock.Now().UTC().Truncate(time.Second),
	}
	if err := in.apply(&site); err != nil {
		return model.Site{}, err
	}
	err := s.write(ctx, func(ctx context.Context, tx store.Tx) error { return tx.UpsertSite(ctx, site) })
	if err != nil {
		return model.Site{}, err
	}
	return site, nil
}

// Update 는 지정한 값만 바꾼다.
func (s *Service) Update(ctx context.Context, siteID string, in SiteInput) (model.Site, error) {
	var site model.Site
	err := s.write(ctx, func(ctx context.Context, tx store.Tx) (err error) {
		if site, err = tx.GetSite(ctx, siteID); err != nil {
			return err
		}
		retention := site.RetentionDays
		if err := in.apply(&site); err != nil {
			return err
		}
		if err := tx.UpsertSite(ctx, site); err != nil {
			return err
		}
		if site.RetentionDays == retention {
			return nil
		}
		// 바꾼 보관 기간이 다음 플러시에서 적용되게 한다.
		site.CleanedDay = ""
		return tx.UpdateCleanup(ctx, siteID, "", site.DetailFrom)
	})
	if err != nil {
		return model.Site{}, err
	}
	return site, nil
}

// Delete 는 사이트와 그 데이터를 지운다.
func (s *Service) Delete(ctx context.Context, siteID string) error {
	return s.write(ctx, func(ctx context.Context, tx store.Tx) error {
		if _, err := tx.GetSite(ctx, siteID); err != nil {
			return err
		}
		return tx.DeleteSite(ctx, siteID)
	})
}
