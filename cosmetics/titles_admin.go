package cosmetics

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// The title catalogue's admin page (/admin/p/titles): define titles, retire
// them, and grant one by hand. Earning (achievement rewards) and buying (store
// items) both point at a slug defined here.

const titlesAdminPath = "/admin/p/titles"

type titlesAdminVM struct {
	Titles    []TitleDef
	Rarities  []string
	CSRF      string
	Msg, Err  string
	NextOrder int
}

func (p *Plugin) titlesAdmin(c *gin.Context) (template.HTML, error) {
	all, err := p.st.ListTitles(c.Request.Context(), true)
	if err != nil {
		return "", err
	}
	next := 10
	for _, d := range all {
		if d.Ordinal >= next {
			next = d.Ordinal + 10
		}
	}
	return p.render("cosmetics_titles_admin.html", titlesAdminVM{
		Titles: all, Rarities: titleRarities, CSRF: pluginapi.CSRFToken(p.core, c),
		Msg: c.Query("msg"), Err: c.Query("err"), NextOrder: next,
	})
}

func (p *Plugin) adminBack(c *gin.Context, key, val string) (template.HTML, error) {
	c.Redirect(http.StatusSeeOther, titlesAdminPath+"?"+url.Values{key: {val}}.Encode())
	return "", nil
}

// adminSaveTitle creates a title or edits one (same slug).
func (p *Plugin) adminSaveTitle(c *gin.Context) (template.HTML, error) {
	ord, _ := strconv.Atoi(strings.TrimSpace(c.PostForm("ordinal")))
	d, problem := cleanTitleDef(TitleDef{
		Slug:        c.PostForm("slug"),
		Text:        c.PostForm("text"),
		Rarity:      c.PostForm("rarity"),
		Description: c.PostForm("description"),
		Active:      c.PostForm("active") == "1",
		Ordinal:     ord,
	})
	if problem != "" {
		return p.adminBack(c, "err", problem)
	}
	if err := p.st.SaveTitle(c.Request.Context(), d); err != nil {
		return "", err
	}
	return p.adminBack(c, "msg", "Saved “"+d.Text+"”.")
}

// adminGrantTitle hands a title to a member by username.
func (p *Plugin) adminGrantTitle(c *gin.Context) (template.HTML, error) {
	ctx := c.Request.Context()
	name := strings.TrimSpace(c.PostForm("username"))
	slug := strings.TrimSpace(c.PostForm("slug"))
	if p.core.Users == nil {
		return p.adminBack(c, "err", "this site has no user directory to look the member up in")
	}
	u, err := p.core.Users.GetByUsername(ctx, name)
	if err != nil {
		return "", err
	}
	if u == nil {
		return p.adminBack(c, "err", "no member called "+name)
	}
	granted, err := p.st.GrantTitle(ctx, u.ID, slug, SourceGrant)
	if errors.Is(err, errUnknownTitle) {
		return p.adminBack(c, "err", "no active title "+slug)
	}
	if err != nil {
		return "", err
	}
	if !granted {
		return p.adminBack(c, "msg", u.Username+" already holds "+slug+".")
	}
	return p.adminBack(c, "msg", "Granted "+slug+" to "+u.Username+".")
}
