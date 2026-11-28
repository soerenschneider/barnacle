package media

import (
	"path/filepath"
	"strings"
)

const (
	// Number of dot-separated parts of a filename with language code: name, language, extension.
	minPartsWithLanguage = 3
	// Number of dot-separated parts of a filename with extension: name, extension.
	minPartsWithExtension = 2
	// Number of parts of a language-country code such as "en-US".
	languageCountryParts = 2
)

// Common ISO 639-1 language codes.
//
//nolint:lll // lookup table, wrapping it would only hurt readability
var validLanguageCodes = map[string]bool{
	"aa": true, "AA": true, "ab": true, "AB": true, "ae": true, "AE": true, "af": true, "AF": true, "ak": true, "AK": true, "am": true, "AM": true,
	"an": true, "AN": true, "ar": true, "AR": true, "as": true, "AS": true, "av": true, "AV": true, "ay": true, "AY": true, "az": true, "AZ": true,
	"ba": true, "BA": true, "be": true, "BE": true, "bg": true, "BG": true, "bh": true, "BH": true, "bi": true, "BI": true, "bm": true, "BM": true,
	"bn": true, "BN": true, "bo": true, "BO": true, "br": true, "BR": true, "bs": true, "BS": true, "ca": true, "CA": true, "ce": true, "CE": true,
	"ch": true, "CH": true, "co": true, "CO": true, "cr": true, "CR": true, "cs": true, "CS": true, "cu": true, "CU": true, "cv": true, "CV": true,
	"cy": true, "CY": true, "da": true, "DA": true, "de": true, "DE": true, "dv": true, "DV": true, "dz": true, "DZ": true, "ee": true, "EE": true,
	"el": true, "EL": true, "en": true, "EN": true, "eo": true, "EO": true, "es": true, "ES": true, "et": true, "ET": true, "eu": true, "EU": true,
	"fa": true, "FA": true, "ff": true, "FF": true, "fi": true, "FI": true, "fj": true, "FJ": true, "fo": true, "FO": true, "fr": true, "FR": true,
	"fy": true, "FY": true, "ga": true, "GA": true, "gd": true, "GD": true, "gl": true, "GL": true, "gn": true, "GN": true, "gu": true, "GU": true,
	"gv": true, "GV": true, "ha": true, "HA": true, "he": true, "HE": true, "hi": true, "HI": true, "ho": true, "HO": true, "hr": true, "HR": true,
	"ht": true, "HT": true, "hu": true, "HU": true, "hy": true, "HY": true, "hz": true, "HZ": true, "ia": true, "IA": true, "id": true, "ID": true,
	"ie": true, "IE": true, "ig": true, "IG": true, "ii": true, "II": true, "ik": true, "IK": true, "io": true, "IO": true, "is": true, "IS": true,
	"it": true, "IT": true, "iu": true, "IU": true, "ja": true, "JA": true, "jv": true, "JV": true, "ka": true, "KA": true, "kg": true, "KG": true,
	"ki": true, "KI": true, "kj": true, "KJ": true, "kk": true, "KK": true, "kl": true, "KL": true, "km": true, "KM": true, "kn": true, "KN": true,
	"ko": true, "KO": true, "kr": true, "KR": true, "ks": true, "KS": true, "ku": true, "KU": true, "kv": true, "KV": true, "kw": true, "KW": true,
	"ky": true, "KY": true, "la": true, "LA": true, "lb": true, "LB": true, "lg": true, "LG": true, "li": true, "LI": true, "ln": true, "LN": true,
	"lo": true, "LO": true, "lt": true, "LT": true, "lu": true, "LU": true, "lv": true, "LV": true, "mg": true, "MG": true, "mh": true, "MH": true,
	"mi": true, "MI": true, "mk": true, "MK": true, "ml": true, "ML": true, "mn": true, "MN": true, "mr": true, "MR": true, "ms": true, "MS": true,
	"mt": true, "MT": true, "my": true, "MY": true, "na": true, "NA": true, "nb": true, "NB": true, "nd": true, "ND": true, "ne": true, "NE": true,
	"ng": true, "NG": true, "nl": true, "NL": true, "nn": true, "NN": true, "no": true, "NO": true, "nr": true, "NR": true, "nv": true, "NV": true,
	"ny": true, "NY": true, "oc": true, "OC": true, "oj": true, "OJ": true, "om": true, "OM": true, "or": true, "OR": true, "os": true, "OS": true,
	"pa": true, "PA": true, "pi": true, "PI": true, "pl": true, "PL": true, "ps": true, "PS": true, "pt": true, "PT": true, "qu": true, "QU": true,
	"rm": true, "RM": true, "rn": true, "RN": true, "ro": true, "RO": true, "ru": true, "RU": true, "rw": true, "RW": true, "sa": true, "SA": true,
	"sc": true, "SC": true, "sd": true, "SD": true, "se": true, "SE": true, "sg": true, "SG": true, "si": true, "SI": true, "sk": true, "SK": true,
	"sl": true, "SL": true, "sm": true, "SM": true, "sn": true, "SN": true, "so": true, "SO": true, "sq": true, "SQ": true, "sr": true, "SR": true,
	"ss": true, "SS": true, "st": true, "ST": true, "su": true, "SU": true, "sv": true, "SV": true, "sw": true, "SW": true, "ta": true, "TA": true,
	"te": true, "TE": true, "tg": true, "TG": true, "th": true, "TH": true, "ti": true, "TI": true, "tk": true, "TK": true, "tl": true, "TL": true,
	"tn": true, "TN": true, "to": true, "TO": true, "tr": true, "TR": true, "ts": true, "TS": true, "tt": true, "TT": true, "tw": true, "TW": true,
	"ty": true, "TY": true, "ug": true, "UG": true, "uk": true, "UK": true, "ur": true, "UR": true, "uz": true, "UZ": true, "ve": true, "VE": true,
	"vi": true, "VI": true, "vo": true, "VO": true, "wa": true, "WA": true, "wo": true, "WO": true, "xh": true, "XH": true, "yi": true, "YI": true,
	"yo": true, "YO": true, "za": true, "ZA": true, "zh": true, "ZH": true, "zu": true, "ZU": true,
}

// Common ISO 3166-1 alpha-2 country codes.
var validCountryCodes = map[string]bool{
	"AD": true, "ad": true, "AE": true, "ae": true, "AF": true, "af": true,
	"AG": true, "ag": true, "AI": true, "ai": true, "AL": true, "al": true,
	"AM": true, "am": true, "AO": true, "ao": true, "AQ": true, "aq": true,
	"AR": true, "ar": true, "AS": true, "as": true, "AT": true, "at": true,
	"AU": true, "au": true, "AW": true, "aw": true, "AX": true, "ax": true,
	"AZ": true, "az": true, "BA": true, "ba": true, "BB": true, "bb": true,
	"BD": true, "bd": true, "BE": true, "be": true, "BF": true, "bf": true,
	"BG": true, "bg": true, "BH": true, "bh": true, "BI": true, "bi": true,
	"BJ": true, "bj": true, "BL": true, "bl": true, "BM": true, "bm": true,
	"BN": true, "bn": true, "BO": true, "bo": true, "BQ": true, "bq": true,
	"BR": true, "br": true, "BS": true, "bs": true, "BT": true, "bt": true,
	"BV": true, "bv": true, "BW": true, "bw": true, "BY": true, "by": true,
	"BZ": true, "bz": true, "CA": true, "ca": true, "CC": true, "cc": true,
	"CD": true, "cd": true, "CF": true, "cf": true, "CG": true, "cg": true,
	"CH": true, "ch": true, "CI": true, "ci": true, "CK": true, "ck": true,
	"CL": true, "cl": true, "CM": true, "cm": true, "CN": true, "cn": true,
	"CO": true, "co": true, "CR": true, "cr": true, "CU": true, "cu": true,
	"CV": true, "cv": true, "CW": true, "cw": true, "CX": true, "cx": true,
	"CY": true, "cy": true, "CZ": true, "cz": true, "DE": true, "de": true,
	"DJ": true, "dj": true, "DK": true, "dk": true, "DM": true, "dm": true,
	"DO": true, "do": true, "DZ": true, "dz": true, "EC": true, "ec": true,
	"EE": true, "ee": true, "EG": true, "eg": true, "EH": true, "eh": true,
	"ER": true, "er": true, "ES": true, "es": true, "ET": true, "et": true,
	"FI": true, "fi": true, "FJ": true, "fj": true, "FK": true, "fk": true,
	"FM": true, "fm": true, "FO": true, "fo": true, "FR": true, "fr": true,
	"GA": true, "ga": true, "GB": true, "gb": true, "GD": true, "gd": true,
	"GE": true, "ge": true, "GF": true, "gf": true, "GG": true, "gg": true,
	"GH": true, "gh": true, "GI": true, "gi": true, "GL": true, "gl": true,
	"GM": true, "gm": true, "GN": true, "gn": true, "GP": true, "gp": true,
	"GQ": true, "gq": true, "GR": true, "gr": true, "GS": true, "gs": true,
	"GT": true, "gt": true, "GU": true, "gu": true, "GW": true, "gw": true,
	"GY": true, "gy": true, "HK": true, "hk": true, "HM": true, "hm": true,
	"HN": true, "hn": true, "HR": true, "hr": true, "HT": true, "ht": true,
	"HU": true, "hu": true, "ID": true, "id": true, "IE": true, "ie": true,
	"IL": true, "il": true, "IM": true, "im": true, "IN": true, "in": true,
	"IO": true, "io": true, "IQ": true, "iq": true, "IR": true, "ir": true,
	"IS": true, "is": true, "IT": true, "it": true, "JE": true, "je": true,
	"JM": true, "jm": true, "JO": true, "jo": true, "JP": true, "jp": true,
	"KE": true, "ke": true, "KG": true, "kg": true, "KH": true, "kh": true,
	"KI": true, "ki": true, "KM": true, "km": true, "KN": true, "kn": true,
	"KP": true, "kp": true, "KR": true, "kr": true, "KW": true, "kw": true,
	"KY": true, "ky": true, "KZ": true, "kz": true, "LA": true, "la": true,
	"LB": true, "lb": true, "LC": true, "lc": true, "LI": true, "li": true,
	"LK": true, "lk": true, "LR": true, "lr": true, "LS": true, "ls": true,
	"LT": true, "lt": true, "LU": true, "lu": true, "LV": true, "lv": true,
	"LY": true, "ly": true, "MA": true, "ma": true, "MC": true, "mc": true,
	"MD": true, "md": true, "ME": true, "me": true, "MF": true, "mf": true,
	"MG": true, "mg": true, "MH": true, "mh": true, "MK": true, "mk": true,
	"ML": true, "ml": true, "MM": true, "mm": true, "MN": true, "mn": true,
	"MO": true, "mo": true, "MP": true, "mp": true, "MQ": true, "mq": true,
	"MR": true, "mr": true, "MS": true, "ms": true, "MT": true, "mt": true,
	"MU": true, "mu": true, "MV": true, "mv": true, "MW": true, "mw": true,
	"MX": true, "mx": true, "MY": true, "my": true, "MZ": true, "mz": true,
	"NA": true, "na": true, "NC": true, "nc": true, "NE": true, "ne": true,
	"NF": true, "nf": true, "NG": true, "ng": true, "NI": true, "ni": true,
	"NL": true, "nl": true, "NO": true, "no": true, "NP": true, "np": true,
	"NR": true, "nr": true, "NU": true, "nu": true, "NZ": true, "nz": true,
	"OM": true, "om": true, "PA": true, "pa": true, "PE": true, "pe": true,
	"PF": true, "pf": true, "PG": true, "pg": true, "PH": true, "ph": true,
	"PK": true, "pk": true, "PL": true, "pl": true, "PM": true, "pm": true,
	"PN": true, "pn": true, "PR": true, "pr": true, "PS": true, "ps": true,
	"PT": true, "pt": true, "PW": true, "pw": true, "PY": true, "py": true,
	"QA": true, "qa": true, "RE": true, "re": true, "RO": true, "ro": true,
	"RS": true, "rs": true, "RU": true, "ru": true, "RW": true, "rw": true,
	"SA": true, "sa": true, "SB": true, "sb": true, "SC": true, "sc": true,
	"SD": true, "sd": true, "SE": true, "se": true, "SG": true, "sg": true,
	"SH": true, "sh": true, "SI": true, "si": true, "SJ": true, "sj": true,
	"SK": true, "sk": true, "SL": true, "sl": true, "SM": true, "sm": true,
	"SN": true, "sn": true, "SO": true, "so": true, "SR": true, "sr": true,
	"SS": true, "ss": true, "ST": true, "st": true, "SV": true, "sv": true,
	"SX": true, "sx": true, "SY": true, "sy": true, "SZ": true, "sz": true,
	"TC": true, "tc": true, "TD": true, "td": true, "TF": true, "tf": true,
	"TG": true, "tg": true, "TH": true, "th": true, "TJ": true, "tj": true,
	"TK": true, "tk": true, "TL": true, "tl": true, "TM": true, "tm": true,
	"TN": true, "tn": true, "TO": true, "to": true, "TR": true, "tr": true,
	"TT": true, "tt": true, "TV": true, "tv": true, "TW": true, "tw": true,
	"TZ": true, "tz": true, "UA": true, "ua": true, "UG": true, "ug": true,
	"UM": true, "um": true, "US": true, "us": true, "UY": true, "uy": true,
	"UZ": true, "uz": true, "VA": true, "va": true, "VC": true, "vc": true,
	"VE": true, "ve": true, "VG": true, "vg": true, "VI": true, "vi": true,
	"VN": true, "vn": true, "VU": true, "vu": true, "WF": true, "wf": true,
	"WS": true, "ws": true, "YE": true, "ye": true, "YT": true, "yt": true,
	"ZA": true, "za": true, "ZM": true, "zm": true, "ZW": true, "zw": true,
}

// LanguageInfo contains the extracted language and country code information.
type LanguageInfo struct {
	Valid        bool
	LanguageCode string // e.g., "de" or "en"
	CountryCode  string // e.g., "US" (empty if no country code)
}

// HasLanguageCodeExtension checks if a filename ends with a valid language code and extension
// Returns validation result, language code, and country code (if present).
func HasLanguageCodeExtension(filename string) LanguageInfo {
	base := filepath.Base(filename)
	parts := strings.Split(base, ".")

	// Need at least 3 parts: name, language, extension
	if len(parts) < minPartsWithLanguage {
		return LanguageInfo{Valid: false}
	}

	// Get the second-to-last part (should be language code)
	langPart := parts[len(parts)-2]

	// Check for language-country format (e.g., "en-US")
	if strings.Contains(langPart, "-") {
		langCountry := strings.Split(langPart, "-")
		if len(langCountry) != languageCountryParts {
			return LanguageInfo{Valid: false}
		}

		langCode := langCountry[0]
		countryCode := langCountry[1]

		if validLanguageCodes[langCode] && validCountryCodes[countryCode] {
			return LanguageInfo{
				Valid:        true,
				LanguageCode: langCode,
				CountryCode:  countryCode,
			}
		}
		return LanguageInfo{Valid: false}
	}

	// Check for simple language code (e.g., "de")
	langCode := langPart
	if validLanguageCodes[langCode] {
		return LanguageInfo{
			Valid:        true,
			LanguageCode: langCode,
			CountryCode:  "",
		}
	}

	return LanguageInfo{Valid: false}
}

// StripLangAndExtension removes the language code and extension from a filename
// Examples:
//
//	"name.de.srt" -> "name"
//	"video.en-US.mp4" -> "video"
//	"file.test.de.srt" -> "file.test"
//	"document.txt" -> "document" (no language code, just removes extension)
func StripLangAndExtension(filename string) string {
	base := filepath.Base(filename)
	parts := strings.Split(base, ".")

	// Need at least one part
	if len(parts) == 0 {
		return ""
	}

	// Check if it has a valid language code
	info := HasLanguageCodeExtension(filename)

	if info.Valid && len(parts) >= minPartsWithLanguage {
		// Remove both language code and extension (last 2 parts)
		return strings.Join(parts[:len(parts)-2], ".")
	}

	// No valid language code, just remove extension
	if len(parts) >= minPartsWithExtension {
		return strings.Join(parts[:len(parts)-1], ".")
	}

	// No extension at all
	return base
}
