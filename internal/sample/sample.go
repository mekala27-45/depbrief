// Package sample holds the worked example behind the demo command
// and the live demo page: a small npm project taking a security
// patch, a major migration, a documented minor step, one upgrade
// with no changelog coverage, an addition, and a removal.
package sample

// OldPackageJSON is the manifest before the update.
const OldPackageJSON = `{
  "name": "storefront",
  "dependencies": {
    "axios": "^1.6.0",
    "lodash": "^4.17.20",
    "react": "^18.2.0",
    "moment": "^2.29.4",
    "left-pad": "^1.3.0"
  },
  "devDependencies": {
    "vite": "^5.0.0"
  }
}
`

// NewPackageJSON is the manifest after the update.
const NewPackageJSON = `{
  "name": "storefront",
  "dependencies": {
    "axios": "^1.7.0",
    "lodash": "^4.17.21",
    "react": "^19.0.0",
    "date-fns": "^3.6.0",
    "left-pad": "^1.3.0"
  },
  "devDependencies": {
    "vite": "^5.4.0"
  }
}
`

// Notes maps normalized dependency names to changelog text.
var Notes = map[string]string{
	"lodash": `# Changelog

## [4.17.21] - 2021-02-20

### Security

- Fix command injection in the template function (CVE-2021-23337).

### Fixed

- Guard against prototype pollution through merge paths.
`,
	"react": `# Changelog

## [19.0.0] - 2024-12-05

### Breaking changes

- Removed the legacy context API. Migrate to createContext.
- **BREAKING**: ref as a prop replaces forwardRef for function components.

### Deprecated

- Deprecated defaultProps on function components.

### Added

- Actions and the use hook for reading resources in render.

## [18.3.0] - 2024-04-25

### Deprecated

- Deprecated string refs ahead of removal in 19.
`,
	"axios": `# Changelog

## [1.7.0] - 2024-05-20

### Added

- Added fetch adapter support behind a flag.

### Fixed

- Fixed progress events on redirected requests.
`,
	"vite": `# Changelog

## [5.4.0] - 2024-08-08

### Added

- Added environment API preview.

### Fixed

- Fixed sourcemap paths on Windows.
`,
}
