package scanner

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CycloneDXName is the file --cyclonedx writes.
const CycloneDXName = "ai-bom.cdx.json"

// CycloneDX 1.6 JSON, only the fields the AI-BOM uses.
type (
	cdxBOM struct {
		Schema     string       `json:"$schema"`
		Format     string       `json:"bomFormat"`
		Spec       string       `json:"specVersion"`
		Serial     string       `json:"serialNumber,omitempty"`
		Version    int          `json:"version"`
		Metadata   cdxMeta      `json:"metadata"`
		Components []cdxComp    `json:"components"`
		Services   []cdxService `json:"services,omitempty"`
	}
	cdxMeta struct {
		Timestamp string `json:"timestamp,omitempty"`
		Tools     struct {
			Components []cdxComp `json:"components"`
		} `json:"tools"`
		Component *cdxComp  `json:"component,omitempty"`
		Props     []cdxProp `json:"properties,omitempty"`
	}
	cdxComp struct {
		Type     string    `json:"type"`
		Ref      string    `json:"bom-ref,omitempty"`
		Supplier *cdxOrg   `json:"supplier,omitempty"`
		Name     string    `json:"name"`
		Version  string    `json:"version,omitempty"`
		Purl     string    `json:"purl,omitempty"`
		ExtRefs  []cdxExt  `json:"externalReferences,omitempty"`
		Evidence *cdxEvid  `json:"evidence,omitempty"`
		Card     *cdxCard  `json:"modelCard,omitempty"`
		Props    []cdxProp `json:"properties,omitempty"`
	}
	cdxCard struct {
		Params *cdxParams `json:"modelParameters,omitempty"`
		Props  []cdxProp  `json:"properties,omitempty"`
	}
	cdxParams struct {
		Task string `json:"task"`
	}
	cdxService struct {
		Ref           string    `json:"bom-ref"`
		Name          string    `json:"name"`
		Description   string    `json:"description,omitempty"`
		Endpoints     []string  `json:"endpoints,omitempty"`
		TrustBoundary *bool     `json:"x-trust-boundary,omitempty"`
		Data          []cdxData `json:"data,omitempty"`
		Props         []cdxProp `json:"properties,omitempty"`
	}
	cdxOrg struct {
		Name string `json:"name"`
	}
	cdxExt  struct{ Type, URL string }
	cdxData struct {
		Flow           string `json:"flow"`
		Classification string `json:"classification"`
		Description    string `json:"description"`
	}
	cdxEvid struct {
		Occurrences []cdxOcc `json:"occurrences"`
	}
	cdxOcc struct {
		Location string `json:"location"`
		Line     int    `json:"line,omitempty"`
		Context  string `json:"additionalContext,omitempty"`
	}
	cdxProp struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
)

func (e cdxExt) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}{e.Type, e.URL})
}

// purlType maps a manifest's fileKind to its package-url type. jvm and
// swiftpm are left out: their findings carry no group / namespace.
var purlType = map[string]string{"pip": "pypi", "npm": "npm", "gomod": "golang", "cargo": "cargo", "gem": "gem", "nuget": "nuget", "mix": "hex", "pubspec": "pub", "composer": "composer"}

// importEco maps a source file's fileKind to the ecosystem of its imports.
var importEco = map[string]string{"py": "pypi", "js": "npm", "go": "golang", "rs": "cargo", "rb": "gem"}

// tierRank orders tiers for a library shared by several vendors (the openai
// npm package reaching OpenAI and OpenRouter): the strongest one wins.
var tierRank = map[string]int{TierCalled: 4, TierCustomerKey: 3, TierUnlisted: 2, TierMentioned: 1}

// WriteCycloneDX writes the inventory as a CycloneDX 1.6 AI-BOM: a service
// per vendor, a machine-learning-model component per model id, a library
// component per AI package, each with its file:line evidence. The serial
// number and bom-refs come from the content, so an unchanged scan gives the
// same file apart from metadata.timestamp (SOURCE_DATE_EPOCH pins that too).
func WriteCycloneDX(w io.Writer, inv *Inventory) error {
	bom := cdxBuild(inv)
	b, err := json.Marshal(bom) // serial from everything but the timestamp
	if err != nil {
		return err
	}
	h := sha1.Sum(append([]byte("diasso-scan/ai-bom\x00"), b...))
	h[6], h[8] = h[6]&0x0f|0x50, h[8]&0x3f|0x80 // name-based UUID (version 5, RFC 4122 variant)
	bom.Serial = fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
	bom.Metadata.Timestamp = now().UTC().Format(time.RFC3339)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(bom)
}

// modelDate is the snapshot at the end of a model id: gpt-4o-2024-08-06, claude-haiku-4-5-20251001, mistral-large-latest.
var modelDate = regexp.MustCompile(`-(20\d{6}|20\d\d-\d\d-\d\d|latest)(?:$|[-@:])`)

// modelVersion: the snapshot in the id, or the whole id, which is all the code says about the version.
func modelVersion(id string) string {
	if m := modelDate.FindStringSubmatch(id); m != nil {
		return m[1]
	}
	return id
}

// modelCard says where the entry comes from. The task is filled only when the code uses the vendor for one thing.
func modelCard(p *Provider) *cdxCard {
	c := &cdxCard{Props: []cdxProp{{"diasso:model-card", "read from the code that calls the model; the vendor's own model card was not read"}}}
	if len(p.Purposes) == 1 && !strings.Contains(p.Purposes[0], "not determined") {
		c.Params = &cdxParams{p.Purposes[0]}
	}
	return c
}

func cdxBuild(inv *Inventory) cdxBOM {
	bom := cdxBOM{Schema: "http://cyclonedx.org/schema/bom-1.6.schema.json", Format: "CycloneDX", Spec: "1.6", Version: 1, Components: []cdxComp{}}
	tool := cdxComp{Type: "application", Name: "diasso-scan", Version: inv.ToolVersion, ExtRefs: []cdxExt{{"vcs", "https://github.com/diasso-dev/diasso-scan"}}}
	bom.Metadata.Tools.Components = []cdxComp{tool}
	if inv.Repo != "" {
		c := &cdxComp{Type: "application", Ref: "repo:" + inv.Repo, Name: inv.Repo}
		if strings.HasPrefix(inv.Repo, "github.com/") {
			c.ExtRefs = []cdxExt{{"vcs", "https://" + inv.Repo}}
		}
		bom.Metadata.Component = c
	}
	meta := &bom.Metadata.Props
	addProp(meta, "diasso:scanner-version", inv.ToolVersion)
	addProp(meta, "diasso:rules-version", strconv.Itoa(inv.RulesVersion))
	addProp(meta, "diasso:commit", inv.Commit)

	tiers := map[string]string{}
	for _, p := range inv.Providers {
		tiers[p.ID] = p.Tier
	}
	// Libraries: one per declared package (with a purl) or imported module.
	type lib struct {
		c     cdxComp
		provs []string
	}
	libs := map[string]*lib{}
	var keys []string
	libFor := func(key, name string) *lib {
		if l := libs[key]; l != nil {
			return l
		}
		l := &lib{c: cdxComp{Type: "library", Ref: "lib:" + key, Name: name}}
		libs[key] = l
		keys = append(keys, key)
		return l
	}
	occ := func(c *cdxComp, f Finding) {
		ctx := f.Kind + ": " + f.Match
		if f.Dev {
			ctx += " (dev only)"
		}
		if c.Evidence == nil {
			c.Evidence = &cdxEvid{}
		}
		for _, o := range c.Evidence.Occurrences {
			if o.Location == f.File && o.Line == f.Line && o.Context == ctx {
				return
			}
		}
		c.Evidence.Occurrences = append(c.Evidence.Occurrences, cdxOcc{f.File, f.Line, ctx})
	}
	link := func(l *lib, f Finding) {
		occ(&l.c, f)
		for _, p := range l.provs {
			if p == f.Provider {
				return
			}
		}
		l.provs = append(l.provs, f.Provider)
	}
	for _, f := range inv.Findings { // declared packages first, so imports can join them
		if f.Kind != "dependency" || f.Provider == "" {
			continue
		}
		kind := fileKind(f.File)
		eco := purlType[kind]
		if eco == "" {
			eco = kind
		}
		l := libFor(eco+"/"+libKey(eco, f.Match), f.Match)
		if purlType[kind] != "" && l.c.Purl == "" {
			l.c.Purl = purl(eco, f.Match)
		}
		link(l, f)
	}
	for _, f := range inv.Findings {
		eco := importEco[fileKind(f.File)]
		if f.Kind != "import" || f.Provider == "" || eco == "" {
			continue
		}
		name := f.Match
		if s, ok := jvmSDKs[name]; ok { // a Java package joins the artifact that declares it
			eco, name = "jvm", s.artifact
		}
		switch eco {
		case "pypi":
			name, _, _ = strings.Cut(name, ".")
		case "golang": // a package path joins the module that declares it
			for _, k := range keys {
				if m := strings.TrimPrefix(k, "golang/"); m != k && (name == m || strings.HasPrefix(name, m+"/")) {
					name = m
				}
			}
		}
		link(libFor(eco+"/"+libKey(eco, name), name), f)
	}
	sort.Strings(keys)

	byProv := map[string][]Finding{}
	for _, f := range inv.Findings {
		byProv[f.Provider] = append(byProv[f.Provider], f)
	}
	hasLib := map[string]bool{}
	for _, l := range libs {
		for _, p := range l.provs {
			hasLib[p] = true
		}
	}
	for _, p := range inv.Providers {
		props := []cdxProp{}
		addProp(&props, "diasso:provider", p.ID)
		addProp(&props, "diasso:tier", p.Tier)
		for _, m := range p.Models {
			c := cdxComp{Type: "machine-learning-model", Ref: "model:" + p.ID + "/" + m, Supplier: &cdxOrg{p.Name}, Name: m, Version: modelVersion(m), Card: modelCard(&p), Props: props}
			for _, f := range byProv[p.ID] {
				if f.Model == m {
					occ(&c, f)
				}
			}
			bom.Components = append(bom.Components, c)
		}
		if p.Kind == "framework" { // runs in-process: a library, not a service
			if !hasLib[p.ID] { // no package line found: list it under the vendor's name
				l := libFor(p.ID, p.Name)
				for _, f := range byProv[p.ID] {
					link(l, f)
				}
			}
			continue
		}
		s := cdxService{Ref: "service:" + p.ID, Name: p.Name, Description: p.Note, Endpoints: p.Endpoints}
		// A hosted vendor from the table is outside the app. An unlisted
		// endpoint or a self-hosted model may be the app's own: left unset.
		if d := byID[p.ID]; d != nil && p.Kind != "self-hosted" && !d.Local {
			t := true
			s.TrustBoundary = &t
		}
		for _, c := range p.DataCategories {
			s.Data = append(s.Data, cdxData{"inbound", c, "guessed from the names of fields the code sends to this vendor"})
		}
		addProp(&s.Props, "diasso:tier", p.Tier)
		addProp(&s.Props, "diasso:subprocessor", strconv.FormatBool(p.Subprocessor))
		addProp(&s.Props, "diasso:kind", p.Kind)
		addProp(&s.Props, "diasso:reason", p.Reason)
		for _, list := range []struct {
			name string
			vals []string
		}{{"diasso:purpose", p.Purposes}, {"diasso:region", p.Regions}, {"diasso:flag", p.Flags}} {
			for _, v := range list.vals {
				addProp(&s.Props, list.name, v)
			}
		}
		for _, e := range p.Shutdowns { // no sentence: its tense would change the serial number
			addProp(&s.Props, "diasso:model_shutdown", either(len(e.Models) > 0, strings.Join(e.Models, ", "), "all models")+" "+e.Date+" "+e.Source+either(e.Dev, " (dev only)", ""))
		}
		// Services have no evidence field in CycloneDX: file:line goes in properties.
		for _, f := range byProv[p.ID] {
			if f.Kind != "dependency" && f.Kind != "import" && f.Kind != "model" {
				v := f.File + ":" + strconv.Itoa(f.Line) + " " + f.Kind + ": " + f.Match
				if f.Dev {
					v += " (dev only)"
				}
				addProp(&s.Props, "diasso:evidence", v)
			}
		}
		bom.Services = append(bom.Services, s)
	}
	for _, k := range keys {
		l := libs[k]
		best := ""
		for _, p := range l.provs {
			if tierRank[tiers[p]] > tierRank[best] {
				best = tiers[p]
			}
		}
		addProp(&l.c.Props, "diasso:tier", best)
		for _, p := range l.provs {
			addProp(&l.c.Props, "diasso:provider", p)
		}
		if l.c.Purl != "" {
			l.c.Ref = l.c.Purl
		}
		bom.Components = append(bom.Components, l.c)
	}
	return bom
}

// libKey: the name a package is known by in its ecosystem, so an import
// (langchain_openai, async_openai) meets its declaration (langchain-openai,
// async-openai).
func libKey(eco, name string) string {
	switch eco {
	case "pypi":
		return pipNorm(name)
	case "cargo":
		return strings.ReplaceAll(name, "-", "_")
	}
	return name
}

// purl builds a package-url; a scoped npm name keeps its scope as the namespace.
func purl(eco, name string) string {
	if eco == "npm" && strings.HasPrefix(name, "@") {
		name = "%40" + name[1:]
	}
	return "pkg:" + eco + "/" + name
}

func addProp(ps *[]cdxProp, name, value string) {
	if value != "" && value != "0" {
		*ps = append(*ps, cdxProp{name, value})
	}
}
