package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/publish"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// DefaultCaption builds a post caption from the plan: title, subtitle and the
// call to action, all of which already passed the guardrail.
func DefaultCaption(v *store.Video) string {
	var plan struct {
		Title    string `json:"title"`
		Subtitle string `json:"subtitle"`
		CTA      *struct {
			Text string `json:"text"`
			URL  string `json:"url"`
		} `json:"cta"`
	}
	_ = json.Unmarshal(v.Plan, &plan)
	parts := []string{}
	for _, s := range []string{plan.Title, plan.Subtitle} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if plan.CTA != nil {
		cta := strings.TrimSpace(plan.CTA.Text)
		if plan.CTA.URL != "" && !strings.Contains(cta, plan.CTA.URL) {
			cta = strings.TrimSpace(cta + " " + plan.CTA.URL)
		}
		if cta != "" {
			parts = append(parts, cta)
		}
	}
	return strings.Join(parts, "\n\n")
}

// Publish queues posts of a rendered video to the given accounts. Every
// caption is checked against the sources first; a caption that fails is
// refused before anything is sent.
func (r *Runner) Publish(videoID string, reqs []store.PublishRequest) (*store.Video, error) {
	v, err := r.st.Video(videoID)
	if err != nil {
		return nil, err
	}
	if v.Status != store.StatusRendered || !v.HasFile {
		return nil, errors.New("only a rendered video can be published")
	}
	if v.Output != "" && v.Output != "mp4" {
		return nil, errors.New("social platforms take MP4; render this video as MP4 to publish it")
	}
	if len(reqs) == 0 {
		return nil, errors.New("choose at least one account")
	}
	type job struct {
		acc     store.Account
		caption string
	}
	var jobs []job
	for _, rq := range reqs {
		acc, err := r.st.Account(rq.AccountID)
		if err != nil {
			return nil, fmt.Errorf("account %s not found", rq.AccountID)
		}
		caption := strings.TrimSpace(rq.Caption)
		if caption == "" {
			caption = DefaultCaption(v)
		}
		rep, err := r.GuardCaption(caption, v.ProjectID)
		if err != nil {
			return nil, err
		}
		if !rep.OK {
			return nil, fmt.Errorf("the caption for %s makes a claim the sources do not support:\n%s", acc.Name, rep.Summary())
		}
		jobs = append(jobs, job{acc, caption})
	}
	now := time.Now().UTC()
	ids := make([]string, len(jobs))
	v, err = r.st.UpdateVideo(videoID, func(v *store.Video) error {
		for _, p := range v.Posts {
			if p.Status == store.PostPending || p.Status == store.PostPosting {
				return errors.New("this video is already being published; wait for it to finish")
			}
		}
		for i, j := range jobs {
			ids[i] = store.NewID("post")
			v.Posts = append(v.Posts, store.Post{ID: ids[i], AccountID: j.acc.ID, Platform: j.acc.Platform, AccountName: j.acc.Name,
				Caption: j.caption, Status: store.PostPending, CreatedAt: now, UpdatedAt: now})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	go func() {
		for i, j := range jobs {
			r.runPost(videoID, ids[i], j.acc, j.caption)
		}
	}()
	return v, nil
}

func (r *Runner) setPost(videoID, postID string, fn func(p *store.Post)) {
	_, _ = r.st.UpdateVideo(videoID, func(v *store.Video) error {
		for i := range v.Posts {
			if v.Posts[i].ID == postID {
				fn(&v.Posts[i])
				v.Posts[i].UpdatedAt = time.Now().UTC()
			}
		}
		return nil
	})
}

func (r *Runner) runPost(videoID, postID string, acc store.Account, caption string) {
	v, err := r.st.Video(videoID)
	if err != nil {
		return
	}
	r.setPost(videoID, postID, func(p *store.Post) { p.Status = store.PostPosting })
	r.st.LogVideo(videoID, "publishing to %s (%s)", acc.Name, acc.Platform)
	m := publish.Media{
		VideoID: v.ID, Path: filepath.Join(r.st.VideoDir(v.ID), "video.mp4"), PublicURL: r.PublicVideoURL(v.ID),
		Title: v.Title, Kind: v.Kind, Format: v.Format, Duration: v.Duration,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	res, err := r.Poster.Publish(ctx, acc, m, caption)
	if err != nil {
		r.st.LogVideo(videoID, "publishing to %s failed: %v", acc.Name, err)
		r.setPost(videoID, postID, func(p *store.Post) { p.Status, p.Error = store.PostFailed, err.Error() })
		r.emit("video.publish_failed", videoID, map[string]any{"postId": postID, "account": acc.Name, "platform": acc.Platform, "error": err.Error()})
		return
	}
	r.st.LogVideo(videoID, "published to %s", acc.Name)
	r.setPost(videoID, postID, func(p *store.Post) {
		p.Status, p.ExternalID, p.URL, p.Error = store.PostPosted, res.ExternalID, res.URL, ""
	})
	r.emit("video.published", videoID, map[string]any{"postId": postID, "account": acc.Name, "platform": acc.Platform, "url": res.URL})
}

// autoPublish runs after a render: the API caller's list, or, with autopilot
// on, every account marked "publish automatically" that has not had this
// video yet.
func (r *Runner) autoPublish(videoID string) {
	v, err := r.st.Video(videoID)
	if err != nil {
		return
	}
	reqs := v.AutoPublish
	if len(reqs) == 0 && r.Settings().Autopilot {
		posted := map[string]bool{}
		for _, p := range v.Posts {
			if p.Status == store.PostPosted {
				posted[p.AccountID] = true
			}
		}
		for _, a := range r.st.Integrations().Accounts {
			if a.AutoPublish && !posted[a.ID] {
				reqs = append(reqs, store.PublishRequest{AccountID: a.ID})
			}
		}
	}
	if len(reqs) == 0 {
		return
	}
	// The API caller's list is used once.
	_, _ = r.st.UpdateVideo(videoID, func(v *store.Video) error { v.AutoPublish = nil; return nil })
	if _, err := r.Publish(videoID, reqs); err != nil {
		r.st.LogVideo(videoID, "automatic publishing stopped: %v", err)
		r.emit("video.publish_failed", videoID, map[string]any{"error": err.Error()})
	}
}
