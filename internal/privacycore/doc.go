// Package privacycore implements the optional 0Spaggeties privacy record layer.
//
// The package is a defensive stream framing layer. It authenticates and
// encrypts DATA and control records, supports authenticated PAD/COVER records,
// and rejects replayed or malformed frames. It does not claim full DPI or
// traffic-analysis resistance.
package privacycore
