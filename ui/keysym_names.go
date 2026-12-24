// Code generated from X11/keysymdef.h; DO NOT EDIT.

//go:build linux

package ui

import "strings"

// keysymNamesUCS maps the xkb names of the legacy keysyms that stand for a
// character above Latin-1 (Cyrillic_a, Greek_alpha, Arabic_alef, kana, ...) to
// their values; keysymRune turns those into text.
var keysymNamesUCS = func() map[string]uint32 {
	m := map[string]uint32{}
	for _, f := range strings.Fields(keysymNameList) {
		if i := strings.IndexByte(f, ':'); i > 0 {
			var v uint32
			for _, c := range f[i+1:] {
				v = v<<4 | uint32(strings.IndexRune("0123456789abcdef", c))
			}
			m[f[:i]] = v
		}
	}
	return m
}()

const keysymNameList = `
	Aogonek:1a1 breve:1a2 Lstroke:1a3 Lcaron:1a5 Sacute:1a6 Scaron:1a9 Scedilla:1aa Tcaron:1ab
	Zacute:1ac Zcaron:1ae Zabovedot:1af aogonek:1b1 ogonek:1b2 lstroke:1b3 lcaron:1b5 sacute:1b6
	caron:1b7 scaron:1b9 scedilla:1ba tcaron:1bb zacute:1bc doubleacute:1bd zcaron:1be zabovedot:1bf
	Racute:1c0 Abreve:1c3 Lacute:1c5 Cacute:1c6 Ccaron:1c8 Eogonek:1ca Ecaron:1cc Dcaron:1cf
	Dstroke:1d0 Nacute:1d1 Ncaron:1d2 Odoubleacute:1d5 Rcaron:1d8 Uring:1d9 Udoubleacute:1db
	Tcedilla:1de racute:1e0 abreve:1e3 lacute:1e5 cacute:1e6 ccaron:1e8 eogonek:1ea ecaron:1ec
	dcaron:1ef dstroke:1f0 nacute:1f1 ncaron:1f2 odoubleacute:1f5 rcaron:1f8 uring:1f9 udoubleacute:1fb
	tcedilla:1fe abovedot:1ff Hstroke:2a1 Hcircumflex:2a6 Iabovedot:2a9 Gbreve:2ab Jcircumflex:2ac
	hstroke:2b1 hcircumflex:2b6 idotless:2b9 gbreve:2bb jcircumflex:2bc Cabovedot:2c5 Ccircumflex:2c6
	Gabovedot:2d5 Gcircumflex:2d8 Ubreve:2dd Scircumflex:2de cabovedot:2e5 ccircumflex:2e6
	gabovedot:2f5 gcircumflex:2f8 ubreve:2fd scircumflex:2fe kra:3a2 kappa:3a2 Rcedilla:3a3 Itilde:3a5
	Lcedilla:3a6 Emacron:3aa Gcedilla:3ab Tslash:3ac rcedilla:3b3 itilde:3b5 lcedilla:3b6 emacron:3ba
	gcedilla:3bb tslash:3bc ENG:3bd eng:3bf Amacron:3c0 Iogonek:3c7 Eabovedot:3cc Imacron:3cf
	Ncedilla:3d1 Omacron:3d2 Kcedilla:3d3 Uogonek:3d9 Utilde:3dd Umacron:3de amacron:3e0 iogonek:3e7
	eabovedot:3ec imacron:3ef ncedilla:3f1 omacron:3f2 kcedilla:3f3 uogonek:3f9 utilde:3fd umacron:3fe
	overline:47e kana_fullstop:4a1 kana_openingbracket:4a2 kana_closingbracket:4a3 kana_comma:4a4
	kana_conjunctive:4a5 kana_middledot:4a5 kana_WO:4a6 kana_a:4a7 kana_i:4a8 kana_u:4a9 kana_e:4aa
	kana_o:4ab kana_ya:4ac kana_yu:4ad kana_yo:4ae kana_tsu:4af kana_tu:4af prolongedsound:4b0
	kana_A:4b1 kana_I:4b2 kana_U:4b3 kana_E:4b4 kana_O:4b5 kana_KA:4b6 kana_KI:4b7 kana_KU:4b8
	kana_KE:4b9 kana_KO:4ba kana_SA:4bb kana_SHI:4bc kana_SU:4bd kana_SE:4be kana_SO:4bf kana_TA:4c0
	kana_CHI:4c1 kana_TI:4c1 kana_TSU:4c2 kana_TU:4c2 kana_TE:4c3 kana_TO:4c4 kana_NA:4c5 kana_NI:4c6
	kana_NU:4c7 kana_NE:4c8 kana_NO:4c9 kana_HA:4ca kana_HI:4cb kana_FU:4cc kana_HU:4cc kana_HE:4cd
	kana_HO:4ce kana_MA:4cf kana_MI:4d0 kana_MU:4d1 kana_ME:4d2 kana_MO:4d3 kana_YA:4d4 kana_YU:4d5
	kana_YO:4d6 kana_RA:4d7 kana_RI:4d8 kana_RU:4d9 kana_RE:4da kana_RO:4db kana_WA:4dc kana_N:4dd
	voicedsound:4de semivoicedsound:4df Arabic_comma:5ac Arabic_semicolon:5bb Arabic_question_mark:5bf
	Arabic_hamza:5c1 Arabic_maddaonalef:5c2 Arabic_hamzaonalef:5c3 Arabic_hamzaonwaw:5c4
	Arabic_hamzaunderalef:5c5 Arabic_hamzaonyeh:5c6 Arabic_alef:5c7 Arabic_beh:5c8
	Arabic_tehmarbuta:5c9 Arabic_teh:5ca Arabic_theh:5cb Arabic_jeem:5cc Arabic_hah:5cd Arabic_khah:5ce
	Arabic_dal:5cf Arabic_thal:5d0 Arabic_ra:5d1 Arabic_zain:5d2 Arabic_seen:5d3 Arabic_sheen:5d4
	Arabic_sad:5d5 Arabic_dad:5d6 Arabic_tah:5d7 Arabic_zah:5d8 Arabic_ain:5d9 Arabic_ghain:5da
	Arabic_tatweel:5e0 Arabic_feh:5e1 Arabic_qaf:5e2 Arabic_kaf:5e3 Arabic_lam:5e4 Arabic_meem:5e5
	Arabic_noon:5e6 Arabic_ha:5e7 Arabic_heh:5e7 Arabic_waw:5e8 Arabic_alefmaksura:5e9 Arabic_yeh:5ea
	Arabic_fathatan:5eb Arabic_dammatan:5ec Arabic_kasratan:5ed Arabic_fatha:5ee Arabic_damma:5ef
	Arabic_kasra:5f0 Arabic_shadda:5f1 Arabic_sukun:5f2 Serbian_dje:6a1 Macedonia_gje:6a2
	Cyrillic_io:6a3 Ukrainian_ie:6a4 Ukranian_je:6a4 Macedonia_dse:6a5 Ukrainian_i:6a6 Ukranian_i:6a6
	Ukrainian_yi:6a7 Ukranian_yi:6a7 Cyrillic_je:6a8 Serbian_je:6a8 Cyrillic_lje:6a9 Serbian_lje:6a9
	Cyrillic_nje:6aa Serbian_nje:6aa Serbian_tshe:6ab Macedonia_kje:6ac Ukrainian_ghe_with_upturn:6ad
	Byelorussian_shortu:6ae Cyrillic_dzhe:6af Serbian_dze:6af numerosign:6b0 Serbian_DJE:6b1
	Macedonia_GJE:6b2 Cyrillic_IO:6b3 Ukrainian_IE:6b4 Ukranian_JE:6b4 Macedonia_DSE:6b5
	Ukrainian_I:6b6 Ukranian_I:6b6 Ukrainian_YI:6b7 Ukranian_YI:6b7 Cyrillic_JE:6b8 Serbian_JE:6b8
	Cyrillic_LJE:6b9 Serbian_LJE:6b9 Cyrillic_NJE:6ba Serbian_NJE:6ba Serbian_TSHE:6bb
	Macedonia_KJE:6bc Ukrainian_GHE_WITH_UPTURN:6bd Byelorussian_SHORTU:6be Cyrillic_DZHE:6bf
	Serbian_DZE:6bf Cyrillic_yu:6c0 Cyrillic_a:6c1 Cyrillic_be:6c2 Cyrillic_tse:6c3 Cyrillic_de:6c4
	Cyrillic_ie:6c5 Cyrillic_ef:6c6 Cyrillic_ghe:6c7 Cyrillic_ha:6c8 Cyrillic_i:6c9 Cyrillic_shorti:6ca
	Cyrillic_ka:6cb Cyrillic_el:6cc Cyrillic_em:6cd Cyrillic_en:6ce Cyrillic_o:6cf Cyrillic_pe:6d0
	Cyrillic_ya:6d1 Cyrillic_er:6d2 Cyrillic_es:6d3 Cyrillic_te:6d4 Cyrillic_u:6d5 Cyrillic_zhe:6d6
	Cyrillic_ve:6d7 Cyrillic_softsign:6d8 Cyrillic_yeru:6d9 Cyrillic_ze:6da Cyrillic_sha:6db
	Cyrillic_e:6dc Cyrillic_shcha:6dd Cyrillic_che:6de Cyrillic_hardsign:6df Cyrillic_YU:6e0
	Cyrillic_A:6e1 Cyrillic_BE:6e2 Cyrillic_TSE:6e3 Cyrillic_DE:6e4 Cyrillic_IE:6e5 Cyrillic_EF:6e6
	Cyrillic_GHE:6e7 Cyrillic_HA:6e8 Cyrillic_I:6e9 Cyrillic_SHORTI:6ea Cyrillic_KA:6eb Cyrillic_EL:6ec
	Cyrillic_EM:6ed Cyrillic_EN:6ee Cyrillic_O:6ef Cyrillic_PE:6f0 Cyrillic_YA:6f1 Cyrillic_ER:6f2
	Cyrillic_ES:6f3 Cyrillic_TE:6f4 Cyrillic_U:6f5 Cyrillic_ZHE:6f6 Cyrillic_VE:6f7
	Cyrillic_SOFTSIGN:6f8 Cyrillic_YERU:6f9 Cyrillic_ZE:6fa Cyrillic_SHA:6fb Cyrillic_E:6fc
	Cyrillic_SHCHA:6fd Cyrillic_CHE:6fe Cyrillic_HARDSIGN:6ff Greek_ALPHAaccent:7a1
	Greek_EPSILONaccent:7a2 Greek_ETAaccent:7a3 Greek_IOTAaccent:7a4 Greek_IOTAdieresis:7a5
	Greek_IOTAdiaeresis:7a5 Greek_OMICRONaccent:7a7 Greek_UPSILONaccent:7a8 Greek_UPSILONdieresis:7a9
	Greek_OMEGAaccent:7ab Greek_accentdieresis:7ae Greek_horizbar:7af Greek_alphaaccent:7b1
	Greek_epsilonaccent:7b2 Greek_etaaccent:7b3 Greek_iotaaccent:7b4 Greek_iotadieresis:7b5
	Greek_iotaaccentdieresis:7b6 Greek_omicronaccent:7b7 Greek_upsilonaccent:7b8
	Greek_upsilondieresis:7b9 Greek_upsilonaccentdieresis:7ba Greek_omegaaccent:7bb Greek_ALPHA:7c1
	Greek_BETA:7c2 Greek_GAMMA:7c3 Greek_DELTA:7c4 Greek_EPSILON:7c5 Greek_ZETA:7c6 Greek_ETA:7c7
	Greek_THETA:7c8 Greek_IOTA:7c9 Greek_KAPPA:7ca Greek_LAMDA:7cb Greek_LAMBDA:7cb Greek_MU:7cc
	Greek_NU:7cd Greek_XI:7ce Greek_OMICRON:7cf Greek_PI:7d0 Greek_RHO:7d1 Greek_SIGMA:7d2
	Greek_TAU:7d4 Greek_UPSILON:7d5 Greek_PHI:7d6 Greek_CHI:7d7 Greek_PSI:7d8 Greek_OMEGA:7d9
	Greek_alpha:7e1 Greek_beta:7e2 Greek_gamma:7e3 Greek_delta:7e4 Greek_epsilon:7e5 Greek_zeta:7e6
	Greek_eta:7e7 Greek_theta:7e8 Greek_iota:7e9 Greek_kappa:7ea Greek_lamda:7eb Greek_lambda:7eb
	Greek_mu:7ec Greek_nu:7ed Greek_xi:7ee Greek_omicron:7ef Greek_pi:7f0 Greek_rho:7f1 Greek_sigma:7f2
	Greek_finalsmallsigma:7f3 Greek_tau:7f4 Greek_upsilon:7f5 Greek_phi:7f6 Greek_chi:7f7 Greek_psi:7f8
	Greek_omega:7f9 leftradical:8a1 topleftradical:8a2 horizconnector:8a3 topintegral:8a4
	botintegral:8a5 vertconnector:8a6 topleftsqbracket:8a7 botleftsqbracket:8a8 toprightsqbracket:8a9
	botrightsqbracket:8aa topleftparens:8ab botleftparens:8ac toprightparens:8ad botrightparens:8ae
	leftmiddlecurlybrace:8af rightmiddlecurlybrace:8b0 lessthanequal:8bc notequal:8bd
	greaterthanequal:8be integral:8bf therefore:8c0 variation:8c1 infinity:8c2 nabla:8c5
	approximate:8c8 similarequal:8c9 ifonlyif:8cd implies:8ce identical:8cf radical:8d6 includedin:8da
	includes:8db intersection:8dc union:8dd logicaland:8de logicalor:8df partialderivative:8ef
	function:8f6 leftarrow:8fb uparrow:8fc rightarrow:8fd downarrow:8fe soliddiamond:9e0
	checkerboard:9e1 ht:9e2 ff:9e3 cr:9e4 lf:9e5 nl:9e8 vt:9e9 lowrightcorner:9ea uprightcorner:9eb
	upleftcorner:9ec lowleftcorner:9ed crossinglines:9ee horizlinescan1:9ef horizlinescan3:9f0
	horizlinescan5:9f1 horizlinescan7:9f2 horizlinescan9:9f3 leftt:9f4 rightt:9f5 bott:9f6 topt:9f7
	vertbar:9f8 emspace:aa1 enspace:aa2 em3space:aa3 em4space:aa4 digitspace:aa5 punctspace:aa6
	thinspace:aa7 hairspace:aa8 emdash:aa9 endash:aaa signifblank:aac ellipsis:aae doubbaselinedot:aaf
	onethird:ab0 twothirds:ab1 onefifth:ab2 twofifths:ab3 threefifths:ab4 fourfifths:ab5 onesixth:ab6
	fivesixths:ab7 careof:ab8 figdash:abb leftanglebracket:abc decimalpoint:abd rightanglebracket:abe
	oneeighth:ac3 threeeighths:ac4 fiveeighths:ac5 seveneighths:ac6 trademark:ac9 signaturemark:aca
	leftopentriangle:acc rightopentriangle:acd emopencircle:ace emopenrectangle:acf
	leftsinglequotemark:ad0 rightsinglequotemark:ad1 leftdoublequotemark:ad2 rightdoublequotemark:ad3
	prescription:ad4 permille:ad5 minutes:ad6 seconds:ad7 latincross:ad9 filledrectbullet:adb
	filledlefttribullet:adc filledrighttribullet:add emfilledcircle:ade emfilledrect:adf
	enopencircbullet:ae0 enopensquarebullet:ae1 openrectbullet:ae2 opentribulletup:ae3
	opentribulletdown:ae4 openstar:ae5 enfilledcircbullet:ae6 enfilledsqbullet:ae7
	filledtribulletup:ae8 filledtribulletdown:ae9 leftpointer:aea rightpointer:aeb club:aec diamond:aed
	heart:aee maltesecross:af0 dagger:af1 doubledagger:af2 checkmark:af3 ballotcross:af4
	musicalsharp:af5 musicalflat:af6 malesymbol:af7 femalesymbol:af8 telephone:af9
	telephonerecorder:afa phonographcopyright:afb caret:afc singlelowquotemark:afd
	doublelowquotemark:afe leftcaret:ba3 rightcaret:ba6 downcaret:ba8 upcaret:ba9 overbar:bc0
	downtack:bc2 upshoe:bc3 downstile:bc4 underbar:bc6 jot:bca quad:bcc uptack:bce circle:bcf
	upstile:bd3 downshoe:bd6 rightshoe:bd8 leftshoe:bda lefttack:bdc righttack:bfc
	hebrew_doublelowline:cdf hebrew_aleph:ce0 hebrew_bet:ce1 hebrew_beth:ce1 hebrew_gimel:ce2
	hebrew_gimmel:ce2 hebrew_dalet:ce3 hebrew_daleth:ce3 hebrew_he:ce4 hebrew_waw:ce5 hebrew_zain:ce6
	hebrew_zayin:ce6 hebrew_chet:ce7 hebrew_het:ce7 hebrew_tet:ce8 hebrew_teth:ce8 hebrew_yod:ce9
	hebrew_finalkaph:cea hebrew_kaph:ceb hebrew_lamed:cec hebrew_finalmem:ced hebrew_mem:cee
	hebrew_finalnun:cef hebrew_nun:cf0 hebrew_samech:cf1 hebrew_samekh:cf1 hebrew_ayin:cf2
	hebrew_finalpe:cf3 hebrew_pe:cf4 hebrew_finalzade:cf5 hebrew_finalzadi:cf5 hebrew_zade:cf6
	hebrew_zadi:cf6 hebrew_qoph:cf7 hebrew_kuf:cf7 hebrew_resh:cf8 hebrew_shin:cf9 hebrew_taw:cfa
	hebrew_taf:cfa Thai_kokai:da1 Thai_khokhai:da2 Thai_khokhuat:da3 Thai_khokhwai:da4 Thai_khokhon:da5
	Thai_khorakhang:da6 Thai_ngongu:da7 Thai_chochan:da8 Thai_choching:da9 Thai_chochang:daa
	Thai_soso:dab Thai_chochoe:dac Thai_yoying:dad Thai_dochada:dae Thai_topatak:daf Thai_thothan:db0
	Thai_thonangmontho:db1 Thai_thophuthao:db2 Thai_nonen:db3 Thai_dodek:db4 Thai_totao:db5
	Thai_thothung:db6 Thai_thothahan:db7 Thai_thothong:db8 Thai_nonu:db9 Thai_bobaimai:dba
	Thai_popla:dbb Thai_phophung:dbc Thai_fofa:dbd Thai_phophan:dbe Thai_fofan:dbf Thai_phosamphao:dc0
	Thai_moma:dc1 Thai_yoyak:dc2 Thai_rorua:dc3 Thai_ru:dc4 Thai_loling:dc5 Thai_lu:dc6 Thai_wowaen:dc7
	Thai_sosala:dc8 Thai_sorusi:dc9 Thai_sosua:dca Thai_hohip:dcb Thai_lochula:dcc Thai_oang:dcd
	Thai_honokhuk:dce Thai_paiyannoi:dcf Thai_saraa:dd0 Thai_maihanakat:dd1 Thai_saraaa:dd2
	Thai_saraam:dd3 Thai_sarai:dd4 Thai_saraii:dd5 Thai_saraue:dd6 Thai_sarauee:dd7 Thai_sarau:dd8
	Thai_sarauu:dd9 Thai_phinthu:dda Thai_maihanakat_maitho:dde Thai_baht:ddf Thai_sarae:de0
	Thai_saraae:de1 Thai_sarao:de2 Thai_saraaimaimuan:de3 Thai_saraaimaimalai:de4 Thai_lakkhangyao:de5
	Thai_maiyamok:de6 Thai_maitaikhu:de7 Thai_maiek:de8 Thai_maitho:de9 Thai_maitri:dea
	Thai_maichattawa:deb Thai_thanthakhat:dec Thai_nikhahit:ded Thai_leksun:df0 Thai_leknung:df1
	Thai_leksong:df2 Thai_leksam:df3 Thai_leksi:df4 Thai_lekha:df5 Thai_lekhok:df6 Thai_lekchet:df7
	Thai_lekpaet:df8 Thai_lekkao:df9 Hangul_Kiyeog:ea1 Hangul_SsangKiyeog:ea2 Hangul_KiyeogSios:ea3
	Hangul_Nieun:ea4 Hangul_NieunJieuj:ea5 Hangul_NieunHieuh:ea6 Hangul_Dikeud:ea7
	Hangul_SsangDikeud:ea8 Hangul_Rieul:ea9 Hangul_RieulKiyeog:eaa Hangul_RieulMieum:eab
	Hangul_RieulPieub:eac Hangul_RieulSios:ead Hangul_RieulTieut:eae Hangul_RieulPhieuf:eaf
	Hangul_RieulHieuh:eb0 Hangul_Mieum:eb1 Hangul_Pieub:eb2 Hangul_SsangPieub:eb3 Hangul_PieubSios:eb4
	Hangul_Sios:eb5 Hangul_SsangSios:eb6 Hangul_Ieung:eb7 Hangul_Jieuj:eb8 Hangul_SsangJieuj:eb9
	Hangul_Cieuc:eba Hangul_Khieuq:ebb Hangul_Tieut:ebc Hangul_Phieuf:ebd Hangul_Hieuh:ebe Hangul_A:ebf
	Hangul_AE:ec0 Hangul_YA:ec1 Hangul_YAE:ec2 Hangul_EO:ec3 Hangul_E:ec4 Hangul_YEO:ec5 Hangul_YE:ec6
	Hangul_O:ec7 Hangul_WA:ec8 Hangul_WAE:ec9 Hangul_OE:eca Hangul_YO:ecb Hangul_U:ecc Hangul_WEO:ecd
	Hangul_WE:ece Hangul_WI:ecf Hangul_YU:ed0 Hangul_EU:ed1 Hangul_YI:ed2 Hangul_I:ed3
	Hangul_J_Kiyeog:ed4 Hangul_J_SsangKiyeog:ed5 Hangul_J_KiyeogSios:ed6 Hangul_J_Nieun:ed7
	Hangul_J_NieunJieuj:ed8 Hangul_J_NieunHieuh:ed9 Hangul_J_Dikeud:eda Hangul_J_Rieul:edb
	Hangul_J_RieulKiyeog:edc Hangul_J_RieulMieum:edd Hangul_J_RieulPieub:ede Hangul_J_RieulSios:edf
	Hangul_J_RieulTieut:ee0 Hangul_J_RieulPhieuf:ee1 Hangul_J_RieulHieuh:ee2 Hangul_J_Mieum:ee3
	Hangul_J_Pieub:ee4 Hangul_J_PieubSios:ee5 Hangul_J_Sios:ee6 Hangul_J_SsangSios:ee7
	Hangul_J_Ieung:ee8 Hangul_J_Jieuj:ee9 Hangul_J_Cieuc:eea Hangul_J_Khieuq:eeb Hangul_J_Tieut:eec
	Hangul_J_Phieuf:eed Hangul_J_Hieuh:eee Hangul_RieulYeorinHieuh:eef Hangul_SunkyeongeumMieum:ef0
	Hangul_SunkyeongeumPieub:ef1 Hangul_PanSios:ef2 Hangul_KkogjiDalrinIeung:ef3
	Hangul_SunkyeongeumPhieuf:ef4 Hangul_YeorinHieuh:ef5 Hangul_AraeA:ef6 Hangul_AraeAE:ef7
	Hangul_J_PanSios:ef8 Hangul_J_KkogjiDalrinIeung:ef9 Hangul_J_YeorinHieuh:efa Korean_Won:eff OE:13bc
	oe:13bd Ydiaeresis:13be EuroSign:20ac KP_Space:ff80 KP_Multiply:ffaa KP_Add:ffab KP_Separator:ffac
	KP_Subtract:ffad KP_Decimal:ffae KP_Divide:ffaf KP_0:ffb0 KP_1:ffb1 KP_2:ffb2 KP_3:ffb3 KP_4:ffb4
	KP_5:ffb5 KP_6:ffb6 KP_7:ffb7 KP_8:ffb8 KP_9:ffb9 KP_Equal:ffbd
`
