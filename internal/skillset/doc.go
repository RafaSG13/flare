// Package skillset finds skills that compete with each other. A harness
// advertises every skill's description to the model on every request; when
// two descriptions claim the same requests, or one name appears twice and one
// copy shadows the other, the model has to guess which skill applies, its
// choice varies between runs, and the descriptions cost tokens either way.
//
// Overlap is lexical: two descriptions overlap when the Jaccard index of their
// content words (lower-cased, stop words removed, plural and -ing/-ed endings
// trimmed) is at least OverlapMin and they share at least SharedMin words. It
// flags candidates for a human or an agent to read, not proven conflicts:
// skills that differ only by a language or a product name overlap on purpose,
// and the words that tell them apart are listed so the reader can judge.
//
// Dependencies: standard library only.
package skillset
