package main

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const providerWaitTimeout = 30 * time.Minute

var waitPollInterval = 2 * time.Second

func deletionErrorDetail(obj map[string]any) string {
	for _, key := range []string{"error", "ovn_error", "last_error"} {
		if detail := toString(obj[key]); detail != "" {
			return detail
		}
	}
	return "the controller reported an error during deletion"
}

func withDefaultWaitTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, providerWaitTimeout)
}

func waitForListedState(ctx context.Context, client *Client, listPath, wrapper, id string, evaluate func(map[string]any) (bool, error)) (map[string]any, error) {
	waitCtx, cancel := withDefaultWaitTimeout(ctx)
	defer cancel()
	for {
		data, err := client.Get(waitCtx, listPath, nil)
		if err != nil {
			return nil, err
		}
		items, err := listItems(data, wrapper)
		if err != nil {
			return nil, err
		}
		obj := findByID(items, id)
		if obj == nil {
			return nil, fmt.Errorf("resource %s disappeared while waiting for completion", id)
		}
		done, err := evaluate(obj)
		if err != nil {
			return nil, err
		}
		if done {
			return obj, nil
		}
		select {
		case <-waitCtx.Done():
			return nil, fmt.Errorf("timed out waiting for resource %s: %w", id, waitCtx.Err())
		case <-time.After(waitPollInterval):
		}
	}
}

func waitForListedDeletion(ctx context.Context, client *Client, listPath, wrapper, id string) error {
	waitCtx, cancel := withDefaultWaitTimeout(ctx)
	defer cancel()
	query := url.Values{"include_deleting": {"true"}}
	for {
		data, err := client.Get(waitCtx, listPath, query)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		items, err := listItems(data, wrapper)
		if err != nil {
			return err
		}
		obj := findByID(items, id)
		if obj == nil {
			return nil
		}
		switch toString(obj["state"]) {
		case "deleted":
			return nil
		case "error":
			return fmt.Errorf("resource %s deletion failed: %s", id, deletionErrorDetail(obj))
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("timed out waiting for resource %s deletion: %w", id, waitCtx.Err())
		case <-time.After(waitPollInterval):
		}
	}
}

func waitForSingleDeletion(ctx context.Context, client *Client, path, wrapper, id string) error {
	waitCtx, cancel := withDefaultWaitTimeout(ctx)
	defer cancel()
	query := url.Values{"include_deleting": {"true"}}
	for {
		data, err := client.Get(waitCtx, path, query)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		obj, err := unwrapObject(data, wrapper)
		if err != nil {
			return err
		}
		switch toString(obj["state"]) {
		case "deleted":
			return nil
		case "error":
			return fmt.Errorf("resource %s deletion failed: %s", id, deletionErrorDetail(obj))
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("timed out waiting for resource %s deletion: %w", id, waitCtx.Err())
		case <-time.After(waitPollInterval):
		}
	}
}

func waitForTemplateReady(ctx context.Context, client *Client, d *schema.ResourceData) (map[string]any, error) {
	return waitForListedState(ctx, client, projectOrGlobalPath("/api/v1/templates", "/api/v1/projects/{project_id}/templates")(d), "templates", d.Id(), func(obj map[string]any) (bool, error) {
		switch toString(obj["state"]) {
		case "preparing", "":
			return false, nil
		case "ready", "disabled":
			return true, nil
		case "error":
			detail := toString(obj["import_error"])
			if detail == "" {
				detail = "the controller reported an unspecified import error"
			}
			return true, fmt.Errorf("template import failed: %s", detail)
		default:
			return true, nil
		}
	})
}

func waitForISOReady(ctx context.Context, client *Client, d *schema.ResourceData) (map[string]any, error) {
	return waitForListedState(ctx, client, resolvePath("/api/v1/projects/{project_id}/isos", d), "isos", d.Id(), func(obj map[string]any) (bool, error) {
		switch toString(obj["state"]) {
		case "preparing", "":
			return false, nil
		case "ready":
			return true, nil
		case "error":
			detail := toString(obj["import_error"])
			if detail == "" {
				detail = "the controller reported an unspecified ISO import error"
			}
			return true, fmt.Errorf("ISO import failed: %s", detail)
		default:
			return true, nil
		}
	})
}

func waitForVolumeSettled(ctx context.Context, client *Client, d *schema.ResourceData) (map[string]any, error) {
	return waitForListedState(ctx, client, resolvePath("/api/v1/projects/{project_id}/volumes", d), "volumes", d.Id(), func(obj map[string]any) (bool, error) {
		switch toString(obj["state"]) {
		case "creating", "attaching", "detaching", "resizing":
			return false, nil
		case "error":
			return true, fmt.Errorf("volume %s entered the error state", d.Id())
		case "deleting", "deleted":
			return true, fmt.Errorf("volume %s was deleted while waiting for completion", d.Id())
		default:
			return true, nil
		}
	})
}

func waitVolumeIfTransitional(ctx context.Context, client *Client, d *schema.ResourceData, volume map[string]any) (map[string]any, error) {
	switch toString(volume["state"]) {
	case "creating", "attaching", "detaching", "resizing":
		return waitForVolumeSettled(ctx, client, d)
	case "error":
		return volume, fmt.Errorf("volume %s entered the error state", d.Id())
	default:
		return volume, nil
	}
}

func waitForSnapshotReady(ctx context.Context, client *Client, listPath, wrapper, id string, allowRevert bool) (map[string]any, error) {
	return waitForListedState(ctx, client, listPath, wrapper, id, func(obj map[string]any) (bool, error) {
		state := toString(obj["state"])
		switch state {
		case "creating", "reverting":
			return false, nil
		case "error":
			detail := toString(obj["error"])
			if detail == "" {
				detail = "the controller reported an unspecified snapshot error"
			}
			return true, fmt.Errorf("snapshot %s failed: %s", id, detail)
		case "ready":
			return true, nil
		case "deleting", "deleted":
			return true, fmt.Errorf("snapshot %s was deleted while waiting for completion", id)
		default:
			if allowRevert && state == "" {
				return false, nil
			}
			return true, nil
		}
	})
}
