package handler

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// For display only. Payment quotes, invoices and settlement never depend on FX.
type shopUSDReference struct {
	Date      string  `json:"date"`
	USDPerCNY float64 `json:"usd_per_cny"`
}

func (r shopUSDReference) valid(now time.Time) bool {
	day, err := time.Parse(time.DateOnly, r.Date)
	return err == nil && !day.After(now) && now.Sub(day) < 5*24*time.Hour && r.USDPerCNY >= 0.05 && r.USDPerCNY <= 0.5
}

func parseShopReference(body []byte, now time.Time) (shopUSDReference, error) {
	var doc struct {
		XMLName xml.Name `xml:"Envelope"`
		Days    []struct {
			Date  string `xml:"time,attr"`
			Rates []struct {
				Currency string  `xml:"currency,attr"`
				Rate     float64 `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube>Cube"`
	}
	bad := errors.New("invalid or stale ECB reference")
	if xml.Unmarshal(body, &doc) != nil || len(doc.Days) != 1 {
		return shopUSDReference{}, bad
	}
	day := doc.Days[0]
	rates := map[string]float64{}
	for _, pair := range day.Rates {
		if pair.Currency != "USD" && pair.Currency != "CNY" {
			continue
		}
		if _, duplicate := rates[pair.Currency]; duplicate || !(pair.Rate > 0 && pair.Rate < 100) {
			return shopUSDReference{}, bad
		}
		rates[pair.Currency] = pair.Rate
	}
	ref := shopUSDReference{Date: day.Date, USDPerCNY: rates["USD"] / rates["CNY"]}
	if !ref.valid(now) {
		return shopUSDReference{}, bad
	}
	return ref, nil
}

func fetchShopReference(ctx context.Context) (shopUSDReference, error) {
	const url = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return shopUSDReference{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return shopUSDReference{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return shopUSDReference{}, errors.New("ECB reference unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return shopUSDReference{}, err
	}
	return parseShopReference(body, time.Now())
}

type shopFXCache struct {
	mu   sync.Mutex
	next time.Time
	last shopUSDReference
}

func (cache *shopFXCache) read(ctx context.Context, now time.Time, fetch func(context.Context) (shopUSDReference, error)) *shopUSDReference {
	cache.mu.Lock()
	if !now.Before(cache.next) {
		// Reserve one refresh slot before doing I/O. Other requests never wait for ECB.
		cache.next = now.Add(10 * time.Minute)
		cache.mu.Unlock()
		ref, err := fetch(ctx)
		cache.mu.Lock()
		if err == nil && ref.valid(now) && ref.Date >= cache.last.Date {
			cache.last = ref
			cache.next = now.Add(time.Hour)
		}
	}
	ref := cache.last
	cache.mu.Unlock()
	if !ref.valid(now) {
		return nil
	}
	return &ref
}

func (h *PublicShopHandler) USDReference(c *gin.Context) {
	ref := h.fx.read(c.Request.Context(), time.Now(), fetchShopReference)
	c.Header("Cache-Control", "public, max-age=300")
	response.Success(c, gin.H{"reference": ref})
}
