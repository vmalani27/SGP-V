package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Chapter represents a reading chapter within a course module.
type Chapter struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Order       int    `json:"order"`
	Assessment  any    `json:"assessment,omitempty"`
}

// ContentLab represents a hands-on lab entry within a course module.
type ContentLab struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ChapterID   string `json:"chapterId,omitempty"`
	Order       int    `json:"order,omitempty"`
}

// CourseItem represents a flattened navigation entry for chapters and labs.
type CourseItem struct {
	Type        string `json:"type"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	ModuleID    string `json:"moduleId"`
	ModuleTitle string `json:"moduleTitle"`
}

// ContentModule represents a course module and its ordered chapters, labs, and items.
type ContentModule struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Order       *int         `json:"order,omitempty"`
	Chapters    []Chapter    `json:"chapters"`
	Labs        []ContentLab `json:"labs,omitempty"`
	Items       []CourseItem `json:"items,omitempty"`
}

// CourseSpec describes the runtime environment metadata for a course.
type CourseSpec struct {
	Host    string `json:"host"`
	Runtime string `json:"runtime"`
	Scope   string `json:"scope"`
}

// QuickLink represents an external reference link attached to a course.
type QuickLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// Course represents full curriculum metadata for a single course.
type Course struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Prerequisites []string        `json:"prerequisites,omitempty"`
	Modules       []ContentModule `json:"modules"`
	Spec          *CourseSpec     `json:"spec,omitempty"`
	KeyTakeaways  []string        `json:"keyTakeaways,omitempty"`
	QuickLinks    []QuickLink     `json:"quickLinks,omitempty"`
}

// CatalogEntry represents a course summary in catalog.json or index.json.
type CatalogEntry struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Level         string `json:"level,omitempty"`
	Stage         string `json:"stage,omitempty"`
	TotalChapters int    `json:"totalChapters,omitempty"`
	TotalLabs     int    `json:"totalLabs,omitempty"`
	Modules       []any  `json:"modules,omitempty"`
}

// LabInstructions represents the response payload for lab instructions.
type LabInstructions struct {
	LabID        string  `json:"lab_id"`
	Title        string  `json:"title"`
	ModuleID     string  `json:"module_id"`
	ChapterID    string  `json:"chapter_id"`
	Instructions *string `json:"instructions"`
}

// Store reads local curriculum content (courses, chapters, labs, and assets) from disk.
type Store struct {
	contentDir string
}

// NewStore constructs a Store rooted at contentDir, defaulting to DefaultDir() when empty.
func NewStore(contentDir string) *Store {
	if contentDir == "" {
		contentDir = DefaultDir()
	}
	return &Store{contentDir: contentDir}
}

var assetMIMETypes = map[string]string{
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".ico":  "image/x-icon",
	".avif": "image/avif",
}

// dataDir resolves the active curriculum data directory (<contentDir>/data or <contentDir>).
// Course directories serve as the readiness signal; catalog-only state falls back to data/ if present.
func (s *Store) dataDir() string {
	dataPath := filepath.Join(s.contentDir, "data")
	if info, err := os.Stat(filepath.Join(dataPath, "courses")); err == nil && info.IsDir() {
		return dataPath
	}
	if info, err := os.Stat(filepath.Join(s.contentDir, "courses")); err == nil && info.IsDir() {
		return s.contentDir
	}
	if info, err := os.Stat(dataPath); err == nil && info.IsDir() {
		return dataPath
	}
	return s.contentDir
}

func validateSegment(val, label string) error {
	if val == "" || val == "." || val == ".." ||
		strings.ContainsAny(val, `/\`) ||
		strings.ContainsRune(val, 0) {
		return fmt.Errorf("invalid %s: %q", label, val)
	}
	return nil
}

func isWithinDir(baseDir, targetPath string) bool {
	cleanBase := filepath.Clean(baseDir)
	cleanTarget := filepath.Clean(targetPath)
	rel, err := filepath.Rel(cleanBase, cleanTarget)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func (s *Store) readDataFile(segments ...string) ([]byte, bool, error) {
	parts := append([]string{s.dataDir()}, segments...)
	target := filepath.Join(parts...)
	data, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

func (s *Store) loadYAML(out any, segments ...string) (bool, error) {
	raw, ok, err := s.readDataFile(segments...)
	if err != nil || !ok {
		return false, err
	}
	if err := yaml.Unmarshal(raw, out); err != nil {
		return false, err
	}
	return true, nil
}

// Version returns the installed content version from <contentDir>/version,
// falling back to <dataDir>/version and finally "dev-local".
func (s *Store) Version() string {
	if ver := ReadLocalVersionFrom(s.contentDir); ver != "" {
		return ver
	}
	dataDir := s.dataDir()
	if dataDir != s.contentDir {
		if ver := ReadLocalVersionFrom(dataDir); ver != "" {
			return ver
		}
	}
	return "dev-local"
}

type rawCatalogCourse struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	Level         string `json:"level,omitempty"`
	Stage         string `json:"stage,omitempty"`
	TotalChapters *int   `json:"totalChapters,omitempty"`
	TotalLabs     *int   `json:"totalLabs,omitempty"`
	Modules       []any  `json:"modules,omitempty"`
}

type rawCatalogFile struct {
	Courses []rawCatalogCourse `json:"courses"`
}

type rawIndexFile struct {
	Courses []CatalogEntry `json:"courses"`
}

// ReadCatalog reads catalog.json from <dataDir>/catalog.json or <contentDir>/catalog.json,
// falling back to index.json. Always returns a non-nil slice.
func (s *Store) ReadCatalog() ([]CatalogEntry, error) {
	dataDir := s.dataDir()

	catalogCandidates := []string{filepath.Join(dataDir, "catalog.json")}
	if dataDir != s.contentDir {
		catalogCandidates = append(catalogCandidates, filepath.Join(s.contentDir, "catalog.json"))
	}

	for _, p := range catalogCandidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var parsed rawCatalogFile
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Courses == nil {
			continue
		}
		entries := make([]CatalogEntry, 0, len(parsed.Courses))
		for _, c := range parsed.Courses {
			totalChapters := 0
			if c.TotalChapters != nil {
				totalChapters = *c.TotalChapters
			} else {
				for _, m := range c.Modules {
					if mMap, ok := m.(map[string]any); ok {
						if chs, ok := mMap["chapters"].([]any); ok {
							totalChapters += len(chs)
						}
					}
				}
			}

			totalLabs := 0
			if c.TotalLabs != nil {
				totalLabs = *c.TotalLabs
			} else {
				for _, m := range c.Modules {
					if mMap, ok := m.(map[string]any); ok {
						if labs, ok := mMap["labs"].([]any); ok {
							totalLabs += len(labs)
						}
					}
				}
			}

			modules := c.Modules
			if modules == nil {
				modules = []any{}
			}

			entries = append(entries, CatalogEntry{
				ID:            c.ID,
				Title:         c.Title,
				Description:   c.Description,
				Level:         c.Level,
				Stage:         c.Stage,
				TotalChapters: totalChapters,
				TotalLabs:     totalLabs,
				Modules:       modules,
			})
		}
		return entries, nil
	}

	indexCandidates := []string{filepath.Join(dataDir, "index.json")}
	if dataDir != s.contentDir {
		indexCandidates = append(indexCandidates, filepath.Join(s.contentDir, "index.json"))
	}

	for _, p := range indexCandidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var parsed rawIndexFile
		if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Courses == nil {
			continue
		}
		return parsed.Courses, nil
	}

	return []CatalogEntry{}, nil
}

type courseYAML struct {
	ID            string         `yaml:"id"`
	Title         string         `yaml:"title"`
	Description   string         `yaml:"description"`
	Prerequisites []string       `yaml:"prerequisites"`
	Modules       []any          `yaml:"modules"`
	Spec          *courseSpecYML `yaml:"spec"`
	KeyTakeaways  []string       `yaml:"keyTakeaways"`
	QuickLinks    []quickLinkYML `yaml:"quickLinks"`
}

type courseSpecYML struct {
	Host    string `yaml:"host"`
	Runtime string `yaml:"runtime"`
	Scope   string `yaml:"scope"`
}

type quickLinkYML struct {
	Label string `yaml:"label"`
	Href  string `yaml:"href"`
}

type moduleItemYAML struct {
	Type     string `yaml:"type"`
	ID       string `yaml:"id"`
	isString bool
}

func (m *moduleItemYAML) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		var s string
		if err := value.Decode(&s); err != nil {
			return err
		}
		m.ID = s
		m.isString = true
		return nil
	}
	type rawModuleItem struct {
		Type string `yaml:"type"`
		ID   string `yaml:"id"`
	}
	var r rawModuleItem
	if err := value.Decode(&r); err != nil {
		return err
	}
	m.Type = r.Type
	m.ID = r.ID
	m.isString = false
	return nil
}

type moduleYAML struct {
	ID          string           `yaml:"id"`
	Title       string           `yaml:"title"`
	Description string           `yaml:"description"`
	Order       *int             `yaml:"order"`
	Items       []moduleItemYAML `yaml:"items"`
}

type labYAML struct {
	Title       string           `yaml:"title"`
	Description string           `yaml:"description"`
	ChapterID   string           `yaml:"chapterId"`
	ChapterIDSn string           `yaml:"chapter_id"`
	Tasks       []map[string]any `yaml:"tasks"`
}

func (s *Store) findModuleID(courseID, itemID string) (string, error) {
	var c courseYAML
	ok, err := s.loadYAML(&c, "courses", courseID, "course.yaml")
	if err != nil || !ok {
		return "", err
	}

	for _, modRef := range c.Modules {
		modID, isStr := modRef.(string)
		if !isStr || validateSegment(modID, "moduleID") != nil {
			continue
		}
		var m moduleYAML
		mOK, mErr := s.loadYAML(&m, "courses", courseID, "modules", modID, "module.yaml")
		if mErr != nil {
			return "", mErr
		}
		if !mOK {
			continue
		}
		for _, it := range m.Items {
			if it.ID == itemID {
				return modID, nil
			}
		}
	}
	return "", nil
}

func (s *Store) getChapterTitle(courseID, moduleID, chapterID string) string {
	raw, ok, err := s.readDataFile("courses", courseID, "modules", moduleID, "chapters", chapterID+".md")
	if err != nil || !ok {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

func (s *Store) readModule(courseID, moduleID string) (*ContentModule, error) {
	var m moduleYAML
	ok, err := s.loadYAML(&m, "courses", courseID, "modules", moduleID, "module.yaml")
	if err != nil || !ok {
		return nil, err
	}

	modID := m.ID
	if modID == "" {
		modID = moduleID
	}
	modTitle := m.Title
	if modTitle == "" {
		modTitle = moduleID
	}

	chapters := []Chapter{}
	labs := []ContentLab{}
	items := []CourseItem{}

	itemOrder := 1
	for _, rawItem := range m.Items {
		if rawItem.isString {
			continue
		}
		if validateSegment(rawItem.ID, "itemID") != nil {
			continue
		}
		switch rawItem.Type {
		case "chapter":
			title := s.getChapterTitle(courseID, moduleID, rawItem.ID)
			if title == "" {
				title = rawItem.ID
			}
			chapters = append(chapters, Chapter{
				ID:          rawItem.ID,
				Title:       title,
				Description: "",
				Order:       itemOrder,
			})
			items = append(items, CourseItem{
				Type:        "chapter",
				ID:          rawItem.ID,
				Title:       title,
				ModuleID:    moduleID,
				ModuleTitle: modTitle,
			})
			itemOrder++
		case "lab":
			var l labYAML
			lOK, _ := s.loadYAML(&l, "courses", courseID, "modules", moduleID, "labs", rawItem.ID, "lab.yaml")
			title := rawItem.ID
			desc := ""
			if lOK {
				if l.Title != "" {
					title = l.Title
				}
				desc = l.Description
			}
			labs = append(labs, ContentLab{
				ID:          rawItem.ID,
				Title:       title,
				Description: desc,
				Order:       itemOrder,
			})
			items = append(items, CourseItem{
				Type:        "lab",
				ID:          rawItem.ID,
				Title:       title,
				ModuleID:    moduleID,
				ModuleTitle: modTitle,
			})
			itemOrder++
		}
	}

	return &ContentModule{
		ID:          modID,
		Title:       modTitle,
		Description: m.Description,
		Order:       m.Order,
		Chapters:    chapters,
		Labs:        labs,
		Items:       items,
	}, nil
}

// ReadCourse reads full course metadata including modules, chapters, labs, and flattened items.
// Returns (nil, nil) when the course does not exist.
func (s *Store) ReadCourse(courseID string) (*Course, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return nil, err
	}

	var c courseYAML
	ok, err := s.loadYAML(&c, "courses", courseID, "course.yaml")
	if err != nil || !ok {
		return nil, err
	}

	modules := []ContentModule{}
	for _, modRef := range c.Modules {
		modID, isStr := modRef.(string)
		if !isStr || validateSegment(modID, "moduleID") != nil {
			continue
		}
		mod, err := s.readModule(courseID, modID)
		if err != nil {
			return nil, err
		}
		if mod != nil {
			modules = append(modules, *mod)
		}
	}

	id := c.ID
	if id == "" {
		id = courseID
	}
	title := c.Title
	if title == "" {
		title = courseID
	}

	var spec *CourseSpec
	if c.Spec != nil {
		spec = &CourseSpec{
			Host:    c.Spec.Host,
			Runtime: c.Spec.Runtime,
			Scope:   c.Spec.Scope,
		}
	}

	var quickLinks []QuickLink
	if len(c.QuickLinks) > 0 {
		quickLinks = make([]QuickLink, len(c.QuickLinks))
		for i, ql := range c.QuickLinks {
			quickLinks[i] = QuickLink{Label: ql.Label, Href: ql.Href}
		}
	}

	return &Course{
		ID:            id,
		Title:         title,
		Description:   c.Description,
		Prerequisites: c.Prerequisites,
		Modules:       modules,
		Spec:          spec,
		KeyTakeaways:  c.KeyTakeaways,
		QuickLinks:    quickLinks,
	}, nil
}

// ReadChapterContent reads the raw Markdown content for a chapter.
// Returns ("", false, nil) when the course, module, or chapter does not exist.
func (s *Store) ReadChapterContent(courseID, chapterID string) (string, bool, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return "", false, err
	}
	if err := validateSegment(chapterID, "chapterID"); err != nil {
		return "", false, err
	}

	modID, err := s.findModuleID(courseID, chapterID)
	if err != nil || modID == "" {
		return "", false, err
	}

	raw, ok, err := s.readDataFile("courses", courseID, "modules", modID, "chapters", chapterID+".md")
	if err != nil || !ok {
		return "", false, err
	}
	return string(raw), true, nil
}

// ReadLabConfig reads lab.yaml for a lab and resolves string environment references
// from environments/<env>.yaml into {"name": envName, ...envDef}.
func (s *Store) ReadLabConfig(courseID, labID string) (map[string]any, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return nil, err
	}
	if err := validateSegment(labID, "labID"); err != nil {
		return nil, err
	}

	modID, err := s.findModuleID(courseID, labID)
	if err != nil || modID == "" {
		return nil, err
	}

	var config map[string]any
	ok, err := s.loadYAML(&config, "courses", courseID, "modules", modID, "labs", labID, "lab.yaml")
	if err != nil || !ok || config == nil {
		return nil, err
	}

	baseConfig := make(map[string]any, len(config))
	for k, v := range config {
		baseConfig[k] = v
	}

	if baseConfig["tasks"] == nil {
		tasks, tOK, tErr := s.ReadLabTasks(courseID, labID)
		if tErr == nil && tOK {
			baseConfig["tasks"] = tasks
		}
	}

	if envName, isStr := baseConfig["environment"].(string); isStr && envName != "" {
		if validateSegment(envName, "environment") == nil {
			var envDef map[string]any
			envOK, envErr := s.loadYAML(&envDef, "environments", envName+".yaml")
			if envErr == nil && envOK && envDef != nil {
				resolved := make(map[string]any, len(envDef)+1)
				resolved["name"] = envName
				for k, v := range envDef {
					resolved[k] = v
				}
				baseConfig["environment"] = resolved
			}
		}
	}

	return baseConfig, nil
}

// ReadLabInstructions reads lab metadata and instructions.md for a lab.
// Returns (nil, nil) when the course or lab cannot be located.
func (s *Store) ReadLabInstructions(courseID, labID string) (*LabInstructions, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return nil, err
	}
	if err := validateSegment(labID, "labID"); err != nil {
		return nil, err
	}

	modID, err := s.findModuleID(courseID, labID)
	if err != nil || modID == "" {
		return nil, err
	}

	var l labYAML
	lOK, lErr := s.loadYAML(&l, "courses", courseID, "modules", modID, "labs", labID, "lab.yaml")
	if lErr != nil {
		return nil, lErr
	}

	title := labID
	chapterID := ""
	if lOK {
		if l.Title != "" {
			title = l.Title
		}
		if l.ChapterID != "" {
			chapterID = l.ChapterID
		} else if l.ChapterIDSn != "" {
			chapterID = l.ChapterIDSn
		}
	}

	var instructions *string
	raw, ok, err := s.readDataFile("courses", courseID, "modules", modID, "labs", labID, "instructions.md")
	if err != nil {
		return nil, err
	}
	if ok {
		str := string(raw)
		instructions = &str
	}

	return &LabInstructions{
		LabID:        labID,
		Title:        title,
		ModuleID:     modID,
		ChapterID:    chapterID,
		Instructions: instructions,
	}, nil
}

// ReadLabTasks returns the tasks slice from lab.yaml for the given lab.
// Returns (nil, false, nil) when the lab is not found.
func (s *Store) ReadLabTasks(courseID, labID string) ([]map[string]any, bool, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return nil, false, err
	}
	if err := validateSegment(labID, "labID"); err != nil {
		return nil, false, err
	}

	modID, err := s.findModuleID(courseID, labID)
	if err != nil || modID == "" {
		return nil, false, err
	}

	var l labYAML
	ok, err := s.loadYAML(&l, "courses", courseID, "modules", modID, "labs", labID, "lab.yaml")
	if err != nil {
		return nil, false, err
	}
	if !ok || l.Tasks == nil {
		return []map[string]any{}, true, nil
	}
	return l.Tasks, true, nil
}

// ReadAsset reads an asset file inside a course directory, blocking path traversal
// outside the course directory, and resolves its MIME type.
func (s *Store) ReadAsset(courseID, assetPath string) ([]byte, string, bool, error) {
	if err := validateSegment(courseID, "courseID"); err != nil {
		return nil, "", false, err
	}
	if assetPath == "" || strings.ContainsRune(assetPath, 0) {
		return nil, "", false, fmt.Errorf("invalid asset path: %q", assetPath)
	}
	if filepath.IsAbs(assetPath) || filepath.VolumeName(assetPath) != "" ||
		strings.HasPrefix(assetPath, "/") || strings.HasPrefix(assetPath, `\`) {
		return nil, "", false, fmt.Errorf("path traversal rejected: %q", assetPath)
	}

	slashPath := strings.ReplaceAll(assetPath, `\`, "/")
	cleaned := path.Clean(slashPath)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return nil, "", false, fmt.Errorf("path traversal rejected: %q", assetPath)
	}

	ext := strings.ToLower(path.Ext(cleaned))
	mimeType := assetMIMETypes[ext]
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	courseDir := filepath.Clean(filepath.Join(s.dataDir(), "courses", courseID))
	relOS := filepath.FromSlash(cleaned)
	candidates := []string{
		filepath.Join(courseDir, "assets", relOS),
		filepath.Join(courseDir, relOS),
	}

	evalCourseDir, evalCourseErr := filepath.EvalSymlinks(courseDir)

	for _, candidate := range candidates {
		if !isWithinDir(courseDir, candidate) {
			return nil, "", false, fmt.Errorf("path traversal rejected: %q", assetPath)
		}
		info, err := os.Stat(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, "", false, err
		}
		if info.IsDir() {
			continue
		}
		if evalCourseErr == nil {
			evalCandidate, err := filepath.EvalSymlinks(candidate)
			if err != nil || !isWithinDir(evalCourseDir, evalCandidate) {
				return nil, "", false, fmt.Errorf("path traversal rejected: %q", assetPath)
			}
		}
		data, err := os.ReadFile(candidate)
		if err != nil {
			return nil, "", false, err
		}
		return data, mimeType, true, nil
	}

	return nil, "", false, nil
}
