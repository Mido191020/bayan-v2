package ucd

// BidiClass represents the Unicode Bidirectional_Class property (UAX #9).
type BidiClass uint8

const (
	BidiL BidiClass = iota
	BidiR
	BidiAL
	BidiEN
	BidiES
	BidiET
	BidiAN
	BidiCS
	BidiNSM
	BidiBN
	BidiB
	BidiS
	BidiWS
	BidiON
	BidiLRE
	BidiLRO
	BidiRLE
	BidiRLO
	BidiPDF
	BidiLRI
	BidiRLI
	BidiFSI
	BidiPDI
)

// JoinType represents the Unicode ArabicShaping Joining_Type property.
type JoinType uint8

const (
	JoinU JoinType = iota // Non_Joining
	JoinC                 // Join_Causing (e.g. U+0640 Tatweel)
	JoinD                 // Dual_Joining
	JoinR                 // Right_Joining
	JoinL                 // Left_Joining
	JoinT                 // Transparent
)

// BracketType represents Bidi_Paired_Bracket_Type.
type BracketType uint8

const (
	BracketNone BracketType = iota
	BracketOpen
	BracketClose
)

// UCDVersion is the pinned Unicode Character Database version.
const UCDVersion = "18.0.0"
