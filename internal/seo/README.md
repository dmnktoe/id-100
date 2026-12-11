# SEO Package

This package provides a centralized SEO configuration and metadata generation for the application.

## Single Source of Truth

All SEO metadata is defined in one place: `config.go`

### Adding a New Page

To add SEO metadata for a new page:

1. Add the page configuration to `config.go`:

```go
"my_new_page": {
    Path:        "/my-new-page",
    Title:       "My New Page - 🏠🆔💯",
    Description: "Description of my new page.",
    Type:        "website",
},
```

2. Add the page key to the `GetStaticPages()` method if you want it in the sitemap.

3. Use the builder in your handler:

```go
baseURL := seo.BaseURL(c.Scheme(), c.Request().Host)
builder := seo.NewBuilder(baseURL)
meta := builder.ForPage("my_new_page")
```

## Usage Examples

### Static Page

```go
builder := seo.NewBuilder(baseURL)
meta := builder.ForPage("leitfaden")
// Returns metadata with title, description, URL, etc.
```

### Dynamic ID Page

```go
builder := seo.NewBuilder(baseURL)
meta := builder.ForID(42, "ID Description", "https://example.com/image.jpg")
// Returns metadata customized for ID #42
```

### Default/Home Page

```go
builder := seo.NewBuilder(baseURL)
meta := builder.Default()
// Returns default homepage metadata
```

### Overview Pages

```go
builder := seo.NewBuilder(baseURL)
meta := builder.ForIndex(page)
// Home page metadata; pages after the first get their own canonical URL
```

## What the Layout Renders

For every page with metadata the layout emits the description, a canonical link, Open Graph and
Twitter tags and, when `StructuredData` is set, a schema.org JSON-LD block. Pages marked `NoIndex`
in `config.go` and pages rendered without metadata (admin area, token error pages) get
`noindex, nofollow` instead of a canonical link.

`seo.BaseURL` prefers the configured `BASE_URL` over the host of the request, so canonical URLs
cannot be redirected to a foreign domain through request headers.

## Sitemap

The sitemap is automatically generated at `/sitemap.xml` and includes:

- All static pages listed in `GetStaticPages()`
- All dynamic ID pages from the database
- Proper priority and change frequency for SEO

The sitemap updates dynamically when the endpoint is accessed, so it always reflects the current state of the application. `/robots.txt` points crawlers to it.
