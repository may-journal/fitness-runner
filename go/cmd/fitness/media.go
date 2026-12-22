package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/prartifact"
)

// mediaPage names the artifact that holds a PR's screenshots and videos. In a
// private repo, pr-check and comment-check fail an image that anyone can open.
const mediaPage = "screenshots"

// mediaDeadline bounds one publish, uploads included.
const mediaDeadline = 10 * time.Minute

// runMedia shows images and videos on a PR's screenshots page, which names the
// commit it was published at, and prints its link. The PR is a link, or a number
// in this repo:
//
//	fitness media publish 12 home.png="Home, dark mode" tap.mp4="Tap a day"
func runMedia(args []string) int {
	if len(args) < 3 || args[0] != "publish" {
		fmt.Fprintln(os.Stderr, "use fitness media publish <PR> <file[=caption]>...")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), mediaDeadline)
	defer cancel()
	link, err := publishMedia(ctx, args[1], mediaFiles(args[2:]))
	if err != nil {
		report.Error("fitness media publish", err)
		return 1
	}
	fmt.Println(link)
	return 0
}

// mediaFiles reads each `<file>` or `<file>=<caption>`.
func mediaFiles(args []string) []prartifact.Attachment {
	files := make([]prartifact.Attachment, len(args))
	for i, arg := range args {
		files[i] = mediaFile(arg)
	}
	return files
}

// mediaFile splits arg at the equals sign that ends a file's name. A name may
// hold one itself, so the file that exists says which.
func mediaFile(arg string) prartifact.Attachment {
	if _, err := os.Stat(arg); err == nil {
		return prartifact.Attachment{Path: arg}
	}
	for i, c := range arg {
		if _, err := os.Stat(arg[:i]); c == '=' && err == nil {
			return prartifact.Attachment{Path: arg[:i], Caption: arg[i+1:]}
		}
	}
	name, _, _ := strings.Cut(arg, "=")
	return prartifact.Attachment{Path: name}
}

// publishMedia replaces the PR's page, unless an image is over 10 MB or a video
// over 100 MB. An Actions job needs `contents: write` and
// `pull-requests: write`.
func publishMedia(ctx context.Context, name string, files []prartifact.Attachment) (string, error) {
	if err := prartifact.CheckAttachments(files); err != nil {
		return "", err
	}
	pr, err := prartifact.ParsePR(name, gitx.OriginSlug("."))
	if err != nil {
		return "", err
	}
	pull, err := prartifact.Look(ctx, pr)
	if err != nil {
		return "", err
	}
	return prartifact.PublishOrComment(ctx, pr, prartifact.Document{
		Name:        mediaPage,
		Body:        fmt.Sprintf("Published at commit %s.", pull.Head),
		Commit:      pull.Head,
		Attachments: files,
	})
}
