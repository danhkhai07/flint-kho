package domain

// Events other domains can listen to. They are published in the transaction that made the change.

type DocumentCompleted struct{ Document *Document }

// DocumentCancelled is sent for drafts too: WasCompleted tells them apart.
type DocumentCancelled struct {
	Document     *Document
	WasCompleted bool
}
