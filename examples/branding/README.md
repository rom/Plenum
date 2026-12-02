# Branding examples

* `example-org-theme.json` — a custom theme. Create it via the Themes page or:
  `curl -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @example-org-theme.json http://localhost:8080/api/v1/themes`
* Upload a logo, background image or font (WOFF2/TTF/OTF) with `POST /api/v1/assets`
  (multipart field `file`) and reference the returned `/api/v1/assets/<id>` URL in
  `logo`, `background.image` or `font_url`.
* Instance-wide branding (product name, colours, the join host shown to the
  audience — e.g. a short custom domain like `live.example.org`) lives in the
  `branding:` section of the YAML config. See `config/plenum.production.yaml`.
* Every theme is validated: colours must be `#RRGGBB`, URLs must be uploaded
  assets or plain https, fonts are a strict allow-list — no CSS injection.
  The theme designer warns when text contrast drops below WCAG AA (4.5:1).
