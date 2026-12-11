package seo

import (
	"fmt"
	"strings"
)

// maxDescriptionLength is roughly what search engines show of a meta description
const maxDescriptionLength = 160

// Metadata holds all SEO-related metadata for a page
type Metadata struct {
	Title       string
	Description string
	ImageURL    string
	// URL is the canonical URL of the page
	URL  string
	Type string // "website" or "article"
	// NoIndex keeps the page out of search results
	NoIndex bool
	// StructuredData is rendered as schema.org JSON-LD when set
	StructuredData map[string]any
}

// Builder helps construct SEO metadata
type Builder struct {
	config  *Config
	baseURL string
}

// NewBuilder creates a new SEO metadata builder
func NewBuilder(baseURL string) *Builder {
	return &Builder{
		config:  GetConfig(),
		baseURL: baseURL,
	}
}

// ForPage returns metadata for a named static page
func (b *Builder) ForPage(pageName string) *Metadata {
	page, exists := b.config.Pages[pageName]
	if !exists {
		// Return default metadata
		return b.Default()
	}

	return &Metadata{
		Title:       page.Title,
		Description: page.Description,
		ImageURL:    b.baseURL + b.config.DefaultImage,
		URL:         b.baseURL + page.Path,
		Type:        page.Type,
		NoIndex:     page.NoIndex,
	}
}

// ForIndex returns metadata for a page of the ID overview. Every page is canonical for itself;
// filters such as the city only narrow the same list and are left out of the canonical URL.
func (b *Builder) ForIndex(page int) *Metadata {
	meta := b.Default()
	if page > 1 {
		meta.URL = fmt.Sprintf("%s/?page=%d", b.baseURL, page)
		meta.StructuredData = nil
	}
	return meta
}

// ForID returns metadata for a specific ID page
func (b *Builder) ForID(idNumber int, idDescription, idImageURL string) *Metadata {
	title := fmt.Sprintf("ID #%d - Innenstadt ID - 100", idNumber)
	description := truncate(idDescription, maxDescriptionLength)
	if description == "" {
		description = fmt.Sprintf("Entdecke ID #%d aus der urbanen Stadtrallye und sieh dir die Beiträge der Teilnehmer*innen an.", idNumber)
	}
	if idImageURL == "" {
		idImageURL = b.baseURL + b.config.DefaultImage
	}
	pageURL := fmt.Sprintf("%s/id/%d", b.baseURL, idNumber)

	return &Metadata{
		Title:       title,
		Description: description,
		ImageURL:    idImageURL,
		URL:         pageURL,
		Type:        "article",
		StructuredData: map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				map[string]any{
					"@type":              "WebPage",
					"@id":                pageURL,
					"url":                pageURL,
					"name":               title,
					"description":        description,
					"inLanguage":         "de",
					"primaryImageOfPage": idImageURL,
					"isPartOf":           map[string]any{"@id": b.websiteID()},
				},
				map[string]any{
					"@type": "BreadcrumbList",
					"itemListElement": []any{
						breadcrumb(1, SiteName, b.baseURL+"/"),
						breadcrumb(2, fmt.Sprintf("ID #%d", idNumber), pageURL),
					},
				},
			},
		},
	}
}

// Default returns the metadata of the home page
func (b *Builder) Default() *Metadata {
	return &Metadata{
		Title:       b.config.DefaultTitle,
		Description: b.config.DefaultDescription,
		ImageURL:    b.baseURL + b.config.DefaultImage,
		URL:         b.baseURL + "/",
		Type:        "website",
		StructuredData: map[string]any{
			"@context":    "https://schema.org",
			"@type":       "WebSite",
			"@id":         b.websiteID(),
			"url":         b.baseURL + "/",
			"name":        SiteName,
			"description": b.config.DefaultDescription,
			"inLanguage":  "de",
		},
	}
}

// websiteID identifies the site as a whole in structured data
func (b *Builder) websiteID() string {
	return b.baseURL + "/#website"
}

func breadcrumb(position int, name, itemURL string) map[string]any {
	return map[string]any{"@type": "ListItem", "position": position, "name": name, "item": itemURL}
}

// truncate shortens s to at most max characters, cutting at a word boundary
func truncate(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	cut := string(runes[:max-1])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}
