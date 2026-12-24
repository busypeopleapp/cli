package testhelpers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"

	_ "embed"
)

// The objects of Seed, by id.
const (
	GroupID      = "0199b000-0000-7000-8000-000000000001"
	ReviewID     = "0199b000-0000-7000-8000-000000000411"
	InProgressID = "0199b000-0000-7000-8000-000000000412"
	AreaID       = "0199b000-0000-7000-8000-000000000521"
	BackendID    = "0199b000-0000-7000-8000-000000000522"
	FrontendID   = "0199b000-0000-7000-8000-000000000523"
	StoreID      = "0199b000-0000-7000-8000-000000000101"
	SiteID       = "0199b000-0000-7000-8000-000000000102"
	MilestoneID  = "0199b000-0000-7000-8000-000000000201"
	BoardID      = "0199b000-0000-7000-8000-000000000301"
	TodoID       = "0199b000-0000-7000-8000-000000000401"
	DoingID      = "0199b000-0000-7000-8000-000000000402"
	PriorityID   = "0199b000-0000-7000-8000-000000000501"
	HighID       = "0199b000-0000-7000-8000-000000000502"
	LowID        = "0199b000-0000-7000-8000-000000000503"
	SizeID       = "0199b000-0000-7000-8000-000000000511"
	SizeHighID   = "0199b000-0000-7000-8000-000000000512"
	BobID        = "0199b000-0000-7000-8000-000000000601"
	SamOneID     = "0199b000-0000-7000-8000-000000000602"
	SamTwoID     = "0199b000-0000-7000-8000-000000000603"
)

// Seed fills the workspace team with the objects of
// testdata/workspace.json: a project group (engineering, with statuses
// Review and In progress, labels area::backend and area::frontend, and
// members the user, its admin, and Bob), two projects
// (store, in engineering, and site), tasks #1 to #3 of store (#1 and #2
// the user's; its task list adds #4, completed, and the statuses of the
// boards' columns), store's milestones (M1 auth, Launch), sprints (1
// closed, 2 current, 3), boards (Main, slug main, and My work with
// filters), statuses (To do from Todo, Doing after To do) and labels (priority::high, priority::low, size::high), and members (the
// user, Bob, two Sams, and one removed). Its routes answer only with the
// workspace header of team.
func (in *Instance) Seed() {
	var data seedData
	if err := json.Unmarshal(seedJSON, &data); err != nil {
		panic(err)
	}
	in.seed("GET /project-groups", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, list(data.ProjectGroups...))
	})
	// One route for every path under /project-groups/ and /projects/,
	// which ServeMux can't tell apart (/projects/by_slug/{slug} and
	// /projects/{id}/boards).
	in.seed("GET /project-groups/{path...}", data.groupRoute)
	in.seed("GET /projects", func(w http.ResponseWriter, r *http.Request) {
		writePage(w, r, data.Projects)
	})
	in.seed("GET /projects/{path...}", data.projectRoute)
	in.seed("GET /workspaces/members", func(w http.ResponseWriter, r *http.Request) {
		email, text := r.URL.Query().Get("email"), strings.ToLower(r.URL.Query().Get("text"))
		var out []map[string]any
		for _, m := range data.Members {
			words := strings.ToLower(
				fmt.Sprint(m[keyEmail], " ", m["first_name"], " ", m["last_name"], " ", m["nickname"]),
			)
			if (email == "" || m[keyEmail] == email) && (text == "" || strings.Contains(words, text)) {
				out = append(out, m)
			}
		}
		writePage(w, r, out)
	})
}

//go:embed testdata/workspace.json
var seedJSON []byte

// seedData is testdata/workspace.json.
type seedData struct {
	ProjectGroups []map[string]any `json:"project_groups"`
	Projects      []map[string]any `json:"projects"`
	Tasks         []map[string]any `json:"tasks"`
	MyTasks       []map[string]any `json:"my_tasks"`
	MyProjects    []map[string]any `json:"my_projects"`
	// InProjects are lists of objects by project id, then by the path
	// after it (/projects/{id}/milestones).
	InProjects map[string]map[string][]map[string]any `json:"in_projects"`
	// InGroups are the same, by project group id
	// (/project-groups/{id}/labels).
	InGroups map[string]map[string][]map[string]any `json:"in_groups"`
	Members  []map[string]any                       `json:"members"`
}

// groupRoute answers the paths under /project-groups/.
func (data *seedData) groupRoute(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.PathValue("path"), "/")
	switch {
	case len(parts) == 2 && parts[0] == "by_slug":
		writeOne(w, find(data.ProjectGroups, keySlug, parts[1]))
	case len(parts) == 1:
		writeOne(w, find(data.ProjectGroups, keyID, parts[0]))
	case len(parts) == 2 && data.InGroups[parts[0]][parts[1]] != nil:
		writePage(w, r, filtered(r, parts[1], data.InGroups[parts[0]][parts[1]]))
	default:
		writeError(w, http.StatusNotFound, "NotFound")
	}
}

// projectRoute answers the paths under /projects/.
func (data *seedData) projectRoute(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.PathValue("path"), "/")
	switch {
	case len(parts) == 2 && parts[0] == "by_slug":
		writeOne(w, find(data.Projects, keySlug, parts[1]))
	case len(parts) == 3 && parts[0] == kindTasks && parts[1] == "by_number":
		n, _ := strconv.Atoi(parts[2])
		writeOne(w, find(data.Tasks, "number", float64(n)))
	case len(parts) == 2 && parts[0] == kindTasks && parts[1] == "mine":
		writePage(w, r, data.MyTasks)
	case len(parts) == 1 && parts[0] == "my":
		writeJSON(w, http.StatusOK, list(data.MyProjects...))
	case len(parts) == 1:
		writeOne(w, find(data.Projects, keyID, parts[0]))
	case len(parts) == 2 && parts[1] == kindTasks:
		data.currentSprint(r, parts[0])
		writePage(w, r, filtered(r, kindTasks, data.InProjects[parts[0]][kindTasks]))
	case len(parts) == 3 && parts[1] == "sprints":
		writeOne(w, data.sprint(parts[0], parts[2]))
	case len(parts) == 2 && data.InProjects[parts[0]][parts[1]] != nil:
		writePage(w, r, filtered(r, parts[1], data.InProjects[parts[0]][parts[1]]))
	default:
		writeError(w, http.StatusNotFound, "NotFound")
	}
}

// filtered keeps the items of a list the request asks for: the admins
// of members (admin=true), and the tasks of a board's column (status,
// with_status=false, completed_only=true; open tasks otherwise, and the
// completed ones too with completed=true).
func filtered(r *http.Request, kind string, items []map[string]any) []map[string]any {
	q := r.URL.Query()
	keep := func(map[string]any) bool { return true }
	switch kind {
	case "members":
		if q.Get("admin") == queryTrue {
			keep = func(m map[string]any) bool { return m["is_admin"] == true }
		}
	case kindTasks:
		keep = func(t map[string]any) bool {
			done := t["completed_at"] != nil
			if q.Get("completed_only") == queryTrue {
				return done
			}
			if done && q.Get("completed") != queryTrue {
				return false
			}
			if !matches(q, "milestone", t["milestone"]) || !matches(q, "sprint", t["sprint"]) {
				return false
			}
			return hasStatus(q, t)
		}
	}
	var out []map[string]any
	for _, item := range items {
		if keep(item) {
			out = append(out, item)
		}
	}
	return out
}

// hasStatus tells whether t has one of the statuses q asks for, or none
// with with_status=false.
func hasStatus(q url.Values, t map[string]any) bool {
	status, _ := t["status"].(string)
	if q.Get("with_status") == "false" && status == "" {
		return true
	}
	if q.Has("status") {
		return slices.Contains(q["status"], status)
	}
	return !q.Has("with_status")
}

// sprint returns the sprint of a project that ref names: its number,
// or current.
func (data *seedData) sprint(project, ref string) map[string]any {
	for _, s := range data.InProjects[project]["sprints"] {
		if (ref == "current" && s["current"] == true) || fmt.Sprint(s["number"]) == ref {
			return s
		}
	}
	return nil
}

// currentSprint replaces current in the sprint filter of r by the
// number of the project's current sprint, as the server reads it.
func (data *seedData) currentSprint(r *http.Request, project string) {
	q := r.URL.Query()
	sprints := q["sprint"]
	if i := slices.Index(sprints, "current"); i >= 0 {
		sprints[i] = fmt.Sprint(data.sprint(project, "current")["number"])
		r.URL.RawQuery = q.Encode()
	}
}

// matches tells whether value is one of the values of the query
// parameter key, or the request doesn't filter on it.
func matches(q url.Values, key string, value any) bool {
	if !q.Has(key) {
		return true
	}
	return value != nil && slices.Contains(q[key], fmt.Sprint(value))
}

const (
	keyID        = "id"
	keySlug      = "slug"
	keyList      = "list"
	keyName      = "name"
	keyEmail     = "email"
	keyMessage   = "message"
	keyVersion   = "version"
	keyState     = "state"
	keyCreatedAt = "created_at"
	keyLastRead  = "last_read_seq"
	kindTasks    = "tasks"
	queryTrue    = "true"
)

// find returns the object whose key is value, nil when none is.
func find(objects []map[string]any, key string, value any) map[string]any {
	for _, o := range objects {
		if o[key] == value {
			return o
		}
	}
	return nil
}

// writeOne answers o, or a 404 when it is nil.
func writeOne(w http.ResponseWriter, o map[string]any) {
	if o == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// seed adds a route of Seed: answered only with team's workspace header,
// as the server does.
func (in *Instance) seed(pattern string, h http.HandlerFunc) {
	in.routes.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(api.HeaderWorkspace) != TeamID {
			writeError(w, http.StatusBadRequest, "MissingWorkspace")
			return
		}
		h(w, r)
	})
}

// writePage answers the items the Range header asks for (items=0-99), as
// the server does: 200 when they are the whole list, else 206 with their
// Content-Range.
func writePage(w http.ResponseWriter, r *http.Request, items []map[string]any) {
	total := len(items)
	start, end := 0, total-1
	if span, ok := strings.CutPrefix(r.Header.Get("Range"), "items="); ok {
		first, last, _ := strings.Cut(span, "-")
		start, _ = strconv.Atoi(first)
		if n, err := strconv.Atoi(last); err == nil {
			end = min(n, end)
		}
	}
	page := []map[string]any{}
	if start <= end {
		page = items[start : end+1]
	}
	if start == 0 && len(page) == total {
		writeJSON(w, http.StatusOK, list(page...))
		return
	}
	w.Header().Set("Content-Range", fmt.Sprintf("items=%d-%d/%d", start, end, total))
	writeJSON(w, http.StatusPartialContent, list(page...))
}

func list(items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{keyList: items}
}
