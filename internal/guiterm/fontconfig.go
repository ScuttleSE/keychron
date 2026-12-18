package guiterm

/*
#cgo pkg-config: fontconfig
#include <fontconfig/fontconfig.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// match finds the font for family, weight and slant. When r is not 0,
// the font must have the rune r. It returns the file and the index, or
// NULL. The caller frees the file.
static char *match(const char *family, int weight, int slant, unsigned int r, int *index) {
	FcPattern *p = FcPatternCreate();
	FcPatternAddString(p, FC_FAMILY, (const FcChar8 *)family);
	FcPatternAddInteger(p, FC_WEIGHT, weight);
	FcPatternAddInteger(p, FC_SLANT, slant);
	FcCharSet *cs = NULL;
	if (r) {
		cs = FcCharSetCreate();
		FcCharSetAddChar(cs, r);
		FcPatternAddCharSet(p, FC_CHARSET, cs);
	}
	FcConfigSubstitute(NULL, p, FcMatchPattern);
	FcDefaultSubstitute(p);
	FcResult res;
	FcPattern *m = FcFontMatch(NULL, p, &res);
	char *out = NULL;
	if (m) {
		FcCharSet *mcs;
		int ok = 1;
		if (r && (FcPatternGetCharSet(m, FC_CHARSET, 0, &mcs) != FcResultMatch || !FcCharSetHasChar(mcs, r)))
			ok = 0;
		FcChar8 *file;
		if (ok && FcPatternGetString(m, FC_FILE, 0, &file) == FcResultMatch) {
			*index = 0;
			FcPatternGetInteger(m, FC_INDEX, 0, index);
			out = strdup((const char *)file);
		}
		FcPatternDestroy(m);
	}
	if (cs)
		FcCharSetDestroy(cs);
	FcPatternDestroy(p);
	return out;
}

// colorFonts lists the colour fonts that have the rune r, best first,
// as "file\tindex\n" lines. The caller frees the result.
static char *colorFonts(const char *family, unsigned int r) {
	FcPattern *p = FcPatternCreate();
	FcPatternAddString(p, FC_FAMILY, (const FcChar8 *)family);
	FcPatternAddBool(p, FC_COLOR, FcTrue);
	FcCharSet *cs = FcCharSetCreate();
	FcCharSetAddChar(cs, r);
	FcPatternAddCharSet(p, FC_CHARSET, cs);
	FcConfigSubstitute(NULL, p, FcMatchPattern);
	FcDefaultSubstitute(p);
	FcResult res;
	FcFontSet *fs = FcFontSort(NULL, p, FcTrue, NULL, &res);
	size_t cap = 1, len = 0;
	char *out = calloc(1, 1);
	for (int i = 0; fs && i < fs->nfont; i++) {
		FcPattern *m = fs->fonts[i];
		FcCharSet *mcs;
		FcBool col;
		FcChar8 *file;
		int index = 0;
		if (FcPatternGetCharSet(m, FC_CHARSET, 0, &mcs) != FcResultMatch || !FcCharSetHasChar(mcs, r))
			continue;
		if (FcPatternGetBool(m, FC_COLOR, 0, &col) != FcResultMatch || !col)
			continue;
		if (FcPatternGetString(m, FC_FILE, 0, &file) != FcResultMatch)
			continue;
		FcPatternGetInteger(m, FC_INDEX, 0, &index);
		size_t need = strlen((const char *)file) + 16;
		out = realloc(out, cap + need);
		cap += need;
		len += snprintf(out + len, need, "%s\t%d\n", (const char *)file, index);
	}
	if (fs)
		FcFontSetDestroy(fs);
	FcCharSetDestroy(cs);
	FcPatternDestroy(p);
	return out;
}
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

// Style is a font style.
type Style int

const (
	Regular Style = iota
	Bold
	Italic
	BoldItalic
)

// fcMatch asks fontconfig for the font file of the family and the style,
// as kitty does. When r is not 0, the font must have r. ok is false when
// no font has r.
func fcMatch(family string, st Style, r rune) (path string, ok bool) {
	weight, slant := C.FC_WEIGHT_REGULAR, C.FC_SLANT_ROMAN
	if st == Bold || st == BoldItalic {
		weight = C.FC_WEIGHT_BOLD
	}
	if st == Italic || st == BoldItalic {
		slant = C.FC_SLANT_ITALIC
	}
	cf := C.CString(family)
	defer C.free(unsafe.Pointer(cf))
	var index C.int
	out := C.match(cf, C.int(weight), C.int(slant), C.uint(r), &index)
	if out == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(out))
	return fmt.Sprintf("%s#%d", C.GoString(out), int(index)), true
}

// fcColorFonts asks fontconfig for the colour fonts that have r, best
// first, as kitty does for an emoji. Each entry is "path#index".
func fcColorFonts(family string, r rune) []string {
	cf := C.CString(family)
	defer C.free(unsafe.Pointer(cf))
	out := C.colorFonts(cf, C.uint(r))
	defer C.free(unsafe.Pointer(out))
	var l []string
	for _, line := range strings.Split(C.GoString(out), "\n") {
		if file, idx, ok := strings.Cut(line, "\t"); ok {
			l = append(l, file+"#"+idx)
		}
	}
	return l
}
