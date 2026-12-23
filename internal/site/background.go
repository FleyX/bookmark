package site

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"strings"
	"time"
)

const Background = "/files/public/bing.jpg"

type BackgroundJob struct {
	Fetch func(context.Context, string) (io.ReadCloser, error)
	Save  func(io.Reader) error
}

func (job BackgroundJob) Run(ctx context.Context) {
	for {
		if err := job.Refresh(ctx); err != nil && ctx.Err() == nil {
			log.Print("获取必应每日一图失败，保留现有背景")
		}
		now := time.Now()
		midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(2*time.Hour, midnight.Sub(now))):
		}
	}
}

func (job BackgroundJob) Refresh(ctx context.Context) error {
	meta, err := job.Fetch(ctx, "/HPImageArchive.aspx?format=js&idx=0&n=1")
	if err != nil {
		return err
	}
	defer meta.Close()
	var doc struct{ Images []struct{ URL string } }
	if json.NewDecoder(io.LimitReader(meta, 1<<20)).Decode(&doc) != nil || len(doc.Images) == 0 || !strings.HasPrefix(doc.Images[0].URL, "/") {
		return errors.New("背景地址无效")
	}
	img, err := job.Fetch(ctx, doc.Images[0].URL)
	if err != nil {
		return err
	}
	defer img.Close()
	return job.Save(img)
}
