package labplasmids

import (
	"context"
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	plasmids "lab-plasmids/internal/plasmids"
)

func snapshotResult(message string, err error) (string, error) {
	if err == nil {
		return message, nil
	}
	var published *plasmids.SnapshotPublishedError
	if errors.As(err, &published) {
		return message + "\n\nWarning: " + err.Error(), nil
	}
	return "", err
}

func backupDatabase(w fyne.Window, store *plasmids.Store) {
	chooseNewDatabasePath(w, func(path string) {
		runCancellableTask(w, "Backup database", func(ctx context.Context) (string, error) {
			return snapshotResult("Database backup saved: "+path, store.BackupContext(ctx, path))
		}, nil)
	})
}

func restoreDatabase(w fyne.Window) {
	dialog.ShowConfirm("Restore database", "Restore a backup into a NEW file. The current database will not change. Restart with --db pointing to the restored file to use it.", func(ok bool) {
		if !ok {
			return
		}
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				errDlg(w, err)
				return
			}
			if reader == nil {
				return
			}
			uri := reader.URI()
			if err := reader.Close(); err != nil {
				errDlg(w, err)
				return
			}
			if uri.Scheme() != "file" {
				errDlg(w, fmt.Errorf("restore requires a local backup file"))
				return
			}
			source := uri.Path()
			chooseNewDatabasePath(w, func(destination string) {
				runCancellableTask(w, "Restore database", func(ctx context.Context) (string, error) {
					message := fmt.Sprintf("Database restored to: %s\n\nCurrent database was not changed. Restart with:\nlab-plasmids --db %q", destination, destination)
					return snapshotResult(message, plasmids.RestoreBackupContext(ctx, source, destination))
				}, nil)
			})
		}, w)
		fd.Show()
	}, w)
}
