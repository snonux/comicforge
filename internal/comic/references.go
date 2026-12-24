package comic

// referenceSet holds the images that keep characters consistent between pages.
// Pinned images (character sheet and cover) go with every request. Only the newest
// page is added to them, because each further page mostly adds drift and cost.
type referenceSet struct {
	pinned [][]byte
	latest []byte
}

func (r *referenceSet) pin(img []byte) {
	if len(img) > 0 {
		r.pinned = append(r.pinned, img)
	}
}

func (r *referenceSet) setLatest(img []byte) {
	if len(img) > 0 {
		r.latest = img
	}
}

func (r *referenceSet) images() [][]byte {
	images := append([][]byte(nil), r.pinned...)
	if len(r.latest) > 0 {
		images = append(images, r.latest)
	}
	return images
}
