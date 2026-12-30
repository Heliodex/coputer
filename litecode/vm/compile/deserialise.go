package compile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/Heliodex/coputer/litecode/internal"
	. "github.com/Heliodex/coputer/litecode/types"
)

type (
	opInfo struct {
		mode, kMode uint8
		hasAux bool
	}

	stream struct {
		data []byte
		pos uint32
		version uint8
	}
)

const (
	expectedBytecodeVersion = 14
	expectedTypesVersion = 3
)

var (
	// opList contains information about the instruction, each instruction is defined in this format:
	// { Name, Mode, KMode, HasAux }
	// Mode specifies what type of registers the instruction uses if any
	//		0 = NONE
	//		1 = A
	//		2 = AB
	//		3 = ABC
	//		4 = AD
	//		5 = AE
	// KMode specifies if the instruction has a register that holds a constant table index, which will be directly converted to the constant in the 2nd pass
	//		0 = NONE
	//		1 = AUX
	//		2 = C
	//		3 = D
	//		4 = AUX import
	//		5 = AUX boolean low 1 bit
	//		6 = AUX number low 24 bits
	//		7 = B
	// HasAux boolean specifies whether the instruction is followed up with an AUX word, which may be used to execute the instruction.
	opList = [90]opInfo{
		{
			mode: 0,
			kMode: 0,
			hasAux: false,
		}, // NOP
		{
			mode: 0,
			kMode: 0,
			hasAux: false,
		}, // BREAK
		{
			mode: 1,
			kMode: 0,
			hasAux: false,
		}, // LOADNIL
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // LOADB
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // LOADN
		{
			mode: 4,
			kMode: 3,
			hasAux: false,
		}, // LOADK
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // MOVE
		{
			mode: 1,
			kMode: 1,
			hasAux: true,
		}, // GETGLOBAL
		{
			mode: 1,
			kMode: 1,
			hasAux: true,
		}, // SETGLOBAL
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // GETUPVAL
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // SETUPVAL
		{
			mode: 1,
			kMode: 0,
			hasAux: false,
		}, // CLOSEUPVALS
		{
			mode: 4,
			kMode: 4,
			hasAux: true,
		}, // GETIMPORT
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // GETTABLE
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // SETTABLE
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // GETTABLEKS
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // SETTABLEKS
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // GETTABLEN
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // SETTABLEN
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // NEWCLOSURE
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // NAMECALL
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // CALL
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // RETURN
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // JUMP
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // JUMPBACK
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // JUMPIF
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // JUMPIFNOT
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFEQ
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFLE
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFLT
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFNOTEQ
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFNOTLE
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // JUMPIFNOTLT
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // ADD
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // SUB
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // MUL
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // DIV
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // MOD
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // POW
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // ADDK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // SUBK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // MULK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // DIVK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // MODK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // POWK
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // AND
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // OR
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // ANDK
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // ORK
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // CONCAT
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // NOT
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // MINUS
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // LENGTH
		{
			mode: 2,
			kMode: 0,
			hasAux: true,
		}, // NEWTABLE
		{
			mode: 4,
			kMode: 3,
			hasAux: false,
		}, // DUPTABLE
		{
			mode: 3,
			kMode: 0,
			hasAux: true,
		}, // SETLIST
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // FORNPREP
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // FORNLOOP
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // FORGLOOP
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // FORGPREP_INEXT
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // FASTCALL3
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // FORGPREP_NEXT
		{
			mode: 0,
			kMode: 0,
			hasAux: false,
		}, // FORGLOOP_NEXT (deprecated)
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // GETVARARGS
		{
			mode: 4,
			kMode: 3,
			hasAux: false,
		}, // DUPCLOSURE
		{
			mode: 1,
			kMode: 0,
			hasAux: false,
		}, // PREPVARARGS
		{
			mode: 1,
			kMode: 1,
			hasAux: true,
		}, // LOADKX
		{
			mode: 5,
			kMode: 0,
			hasAux: false,
		}, // JUMPX
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // FASTCALL
		{
			mode: 5,
			kMode: 0,
			hasAux: false,
		}, // COVERAGE
		{
			mode: 2,
			kMode: 0,
			hasAux: false,
		}, // CAPTURE
		{
			mode: 3,
			kMode: 7,
			hasAux: false,
		}, // SUBRK
		{
			mode: 3,
			kMode: 7,
			hasAux: false,
		}, // DIVRK
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // FASTCALL1
		{
			mode: 3,
			kMode: 0,
			hasAux: true,
		}, // FASTCALL2
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // FASTCALL2K
		{
			mode: 4,
			kMode: 0,
			hasAux: false,
		}, // FORGPREP
		{
			mode: 4,
			kMode: 5,
			hasAux: true,
		}, // JUMPXEQKNIL
		{
			mode: 4,
			kMode: 5,
			hasAux: true,
		}, // JUMPXEQKB
		{
			mode: 4,
			kMode: 6,
			hasAux: true,
		}, // JUMPXEQKN
		{
			mode: 4,
			kMode: 6,
			hasAux: true,
		}, // JUMPXEQKS
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // IDIV
		{
			mode: 3,
			kMode: 2,
			hasAux: false,
		}, // IDIVK
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // GETUDATAKS
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // SETUDATAKS
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // NAMECALLUDATA
		{
			mode: 3,
			kMode: 1,
			hasAux: true,
		}, // NEWCLASSMEMBER
		{
			mode: 3,
			kMode: 0,
			hasAux: true,
		}, // CALLFB
		{
			mode: 4,
			kMode: 0,
			hasAux: true,
		}, // CMPPROTO
		{
			mode: 3,
			kMode: 0,
			hasAux: false,
		}, // FASTPCALL
	}
	errUnsupportedVersion = errors.New("bytecode version mismatch")
	errUnsupportedTypesVersion = errors.New("bytecode type version mismatch")
)

func checkkmode(i *internal.Inst, k []Val) error {
	switch aux, kMode := i.Aux, opList[i.Opcode].kMode; kMode {
	case 0:
		// lel2
	case 1: // AUX
		if aux < uint32(len(k)) { // sometimes huge for some reason
			i.K = k[aux]
		}
	case 2: // C
		if int(i.C) >= len(k) {
			return fmt.Errorf("invalid constant index for C: %d", i.C)
		}

		i.K = k[i.C]
		// fmt.Println("SET K TO", i.K, "FROM", i.C)
	case 3: // D
		if i.D >= int32(len(k)) {
			return fmt.Errorf("invalid constant index for D: %d", i.D)
		}

		i.K = k[i.D]
	case 4: // AUX import
		count := uint8(aux >> 30)
		i.KC = count

		var ki [3]string

		i.KI = &ki
		id0 := aux >> 20 & 0x3ff

		var ok bool

		// don't lmk if this panics
		kid0 := k[id0]

		if ki[0], ok = AsString(kid0); !ok {
			return fmt.Errorf("invalid constant type for K0: %T", kid0)
		}

		// fmt.Println("AUX", ki[0])
		if count < 2 {
			break
		}

		id1 := aux >> 10 & 0x3ff
		kid1 := k[id1]

		if ki[1], ok = AsString(kid1); !ok {
			return fmt.Errorf("invalid constant type for K1: %T", kid1)
		}

		if count < 3 { // should never be >3
			break
		}

		id2 := aux & 0x3ff
		kid2 := k[id2]

		if ki[2], ok = AsString(kid2); !ok {
			return fmt.Errorf("invalid constant type for K2: %T", kid2)
		}
	case 5: // AUX boolean low 1 bit
		i.K = Bool(aux&1 == 1)
		i.KN = aux>>31 == 1
	case 6: // AUX number low 24 bits
		i.K = k[aux&(1<<24-1)]
		i.KN = aux>>31 == 1
	case 7: // B
		i.K = k[i.B]
	default:
		return fmt.Errorf("unknown KMode %d", kMode)
	}

	// fmt.Println("K:", i.K)
	return nil
}

func (s *stream) checkEnd() error {
	if s.pos != uint32(len(s.data)) {
		return errors.New("deserialiser position mismatch")
	}

	return nil
}

func (s *stream) rByte() (b byte) {
	b = s.data[s.pos]
	s.pos++

	return
}

func (s *stream) rBool() bool {
	return s.rByte() != 0
}

func (s *stream) rFloat64() (r float64) {
	r = math.Float64frombits(binary.LittleEndian.Uint64(s.data[s.pos:]))
	s.pos += 8

	return
}

func (s *stream) rUint32() (w uint32) {
	w = binary.LittleEndian.Uint32(s.data[s.pos:])
	s.pos += 4

	return
}

func (s *stream) rVarInt() (r uint32) {
	for i := range 4 {
		v := uint32(s.rByte())
		r |= v & 0b0111_1111 << (i * 7)

		if v&0b1000_0000 == 0 {
			return
		}
	}

	return
}

func (s *stream) rString() (str string) {
	size := s.rVarInt()
	// fmt.Println("String size:", size)
	str = string(s.data[s.pos:][:size])
	s.pos += size

	return
}

// this is the only thing float32s are ever used for anyway
func (s *stream) rVector() (r Vector) {
	for i := range 4 {
		r[i] = math.Float32frombits(s.rUint32())
	}

	return
}

// reads either 1 or 2 words
func (s *stream) readInst(code *[]internal.Inst) (bool, error) {
	value := s.rUint32()
	// fmt.Println(": ", value)
	opcode := uint8(value)
	if int(opcode) >= len(opList) {
		return false, fmt.Errorf("invalid opcode %d", opcode)
	}

	i := internal.Inst{
		Opcode: opcode,
	}
	opinfo := opList[opcode]

	// value >>= 8 // uint24 I guess
	switch opinfo.mode {
	case 5: // other A lol
		if i.A = int32(value >> 8); i.A >= 0x80_0000 { // why no arbitrary width integers, go
			i.A -= 0x100_0000
		}
	case 4: // AD
		i.A = int32(uint8(value >> 8))
		i.D = int32(int16(value >> 16))
	case 3: // ABC
		i.C = uint8(value >> 24)
		fallthrough
	case 2: // AB
		i.B = uint8(value >> 16)
		fallthrough
	case 1: // A
		i.A = int32(uint8(value >> 8)) // 8 bit
	case 0:
	default:
		return false, fmt.Errorf("unknown instruction mode %d", opinfo.mode)
	}

	// fmt.Println("Opcode:", opcode, "A:", i.A, "B:", i.B, "C:", i.C, "D:", i.D)
	if !opinfo.hasAux {
		*code = append(*code, i)

		return false, nil
	}

	i.Aux = s.rUint32()
	// the following slot is the instruction's auxiliary word placeholder
	*code = append(*code, i, {})

	return true, nil
}

func (s *stream) readLineInfo(sizecode uint32) (instLineInfo []uint32) {
	linegaplog2 := s.rByte()
	lineinfo := make([]uint8, sizecode)

	var lastoffset uint8

	for i := range sizecode {
		lastoffset += s.rByte() // yeah this is how the reference implementation does it, whatever hpppens happens
		lineinfo[i] = lastoffset
	}

	intervals := (sizecode-1)>>linegaplog2 + 1
	abslineinfo := make([]uint32, intervals)

	var lastline uint32

	for i := range intervals {
		lastline += s.rUint32()
		// fmt.Println("lastline", lastline)
		abslineinfo[i] = lastline // overflow babyy (faster than % (1 << 32))
	}

	instLineInfo = make([]uint32, sizecode)

	for i, v := range lineinfo {
		// -- p->abslineinfo[pc >> p->linegaplog2] + p->lineinfo[pc];
		// fmt.Println("i:", i, "v:", v)
		// fmt.Println("linegaplog2:", linegaplog2, "abslineinfo:", abslineinfo)
		instLineInfo[i] = abslineinfo[i>>linegaplog2] + uint32(v)
	}

	return
}

func (s *stream) skipUint32() {
	s.pos += 4
}

func (s *stream) skipVarInt() {
	for range 4 {
		if s.rByte()&0b1000_0000 == 0 {
			return
		}
	}
}

func (s *stream) skipDebugInfo() {
	for range s.rVarInt() { // sizelocvars
		s.skipVarInt() // varname
		s.skipVarInt() // startpc
		s.skipVarInt() // endpc

		s.pos++ // reg
		// startpc := s.rVarInt()
		// fmt.Println("startpc:", startpc)
		// endpc := s.rVarInt()
		// fmt.Println("endpc:", endpc)
		// reg := s.rByte()
		// fmt.Println("reg:", reg)
	}

	for range s.rVarInt() { // sizeupvalues
		s.skipVarInt() // upvalue
	}
}

func (s *stream) readProto(stringList []string) (p *internal.Proto, err error) {
	// fmt.Println("Reading proto...", s.data[s.pos:])

	// v12+ prepends each proto with its size in bytes so that unknown trailing
	// data can be skipped over
	var protoSize, protoStart uint32

	if s.version >= 12 {
		protoSize = s.rVarInt()
		protoStart = s.pos
	}

	p = {
		MaxStackSize: s.rByte(),
		NumParams: s.rByte(),
		Nups: s.rByte(),
	}
	// fmt.Println("maxstacksize", p.MaxStackSize, "numparams", p.NumParams, "nups", p.Nups)

	// s.rBool()            // isvararg
	// native := s.rByte() // -- flags
	// if (native&1) != 0 || (native&4) != 0 {
	// return nil, fmt.Errorf("native function not supported")
	// }
	s.pos += 2
	s.pos += s.rVarInt() // typesize
	sizecode := s.rVarInt()

	// fmt.Println("Sizecode:", sizecode)
	// MUST BE A NON-RANGE FOR LOOP
	// because i is incremented if the instruction has aux
	var b int

	for i := uint32(0); i < sizecode; i++ {
		// fmt.Print("code", b)
		hasAux, err := s.readInst(&p.Code)
		if err != nil {
			return nil, fmt.Errorf("readInst %d: %w", i, err)
		}

		if hasAux {
			// fmt.Println("Insts (aux)  ", *p.Code[i-1], *p.Code[i])
			i++
		}

		b++
	}

	sizek := s.rVarInt()
	// fmt.Println("sizek", sizek)
	K := make([]Val, sizek) // krazy

	for i := range sizek {
		kt := s.rByte()

		// fmt.Println("Ktype", i, kt)
		switch kt {
		case 0: // Nil
			// yeah
		case 1: // Bool
			K[i] = Bool(s.rBool())
		case 2: // Number
			K[i] = Num(s.rFloat64())
		case 3: // String
			K[i] = Str(stringList[s.rVarInt()-1])
		case 4: // Import
			// only used with useImportConstants
			s.skipUint32()
		case 5: // Table
			// table shape without constant values; keys have placeholder values
			t := &Table{}

			for range s.rVarInt() {
				key := s.rVarInt()

				t.Set(K[key], Num(0.0))
			}

			K[i] = TableVal(t)
		case 6: // Closure
			// pain in the cranium
			K[i] = Num(float64(s.rVarInt())) // a closure index, not a Luau value
			// fmt.Println("case 6", p.K[i])
		case 7: // Vector
			K[i] = VecVal(s.rVector())
		case 8: // Table with constants
			t := &Table{}

			for range s.rVarInt() {
				key := s.rVarInt()
				cidx := int32(s.rUint32())

				if cidx < 0 {
					continue
				}

				if v := K[cidx]; !IsNil(v) {
					t.Set(K[key], v)
				}
			}

			K[i] = TableVal(t)
		case 10: // Class shape
			// cnid := s.rVarInt()
			s.skipVarInt()

			numProps := s.rVarInt()
			numMethods := s.rVarInt()
			numMembers := numProps + numMethods

			for range numMembers {
				// mid := s.rVarInt()
				s.skipVarInt()
			}
		case 11: // Vector (double precision)
			var v Vector

			for i := range 4 {
				v[i] = float32(s.rFloat64())
			}

			K[i] = VecVal(v)
		default:
			return nil, fmt.Errorf("unknown constant kind %d", kt)
		}
	}

	// fmt.Println ("K:", K)

	// -- 2nd pass to replace constant references in the instruction
	for i := range sizecode {
		// fmt.Println("Checking inst - aux:", p.Code[i].Aux)
		if err := checkkmode(&p.Code[i], K); err != nil {
			return nil, fmt.Errorf("checkkmode %d: %w", i, err)
		}
	}

	sizep := s.rVarInt()
	// fmt.Println("sizep", sizep)
	p.Protos = make([]uint32, sizep)

	for i := range sizep {
		p.Protos[i] = s.rVarInt()
		// fmt.Println("p", i, p.Protos[i])
	}
	// p.LineDefined = s.rVarInt()
	s.skipVarInt()

	if dbgnamei := s.rVarInt(); dbgnamei == 0 {
		p.Dbgname = "(??)"
	} else {
		i := dbgnamei - 1
		if i >= uint32(len(stringList)) {
			return nil, fmt.Errorf("invalid dbgname index %d", dbgnamei)
		}

		p.Dbgname = stringList[i]
	}

	// LineInfoEnabled
	lineinfo := s.rBool()
	// fmt.Println("lineinfo", lineinfo)
	if lineinfo {
		p.InstLineInfo = s.readLineInfo(sizecode)
	}

	debuginfo := s.rBool()
	// fmt.Println("debuginfo", debuginfo)
	if debuginfo {
		s.skipDebugInfo()
	}

	// new in v11
	feedbackvecsize := s.rVarInt()

	// fmt.Println("feedbackvecsize", feedbackvecsize)
	// feedbackvec := make([]uint32, feedbackvecsize)
	for i := range feedbackvecsize {
		if slottype := s.rByte(); slottype != 0 {
			return nil, fmt.Errorf("unexpected feedback slot %d type %d", i, slottype)
		}
		// pc := s.rVarInt()
		s.skipVarInt()
	}

	// v12+ may append a cost value (when LPF_INLINABLE is set) and/or other
	// unknown data; the size prefix read at the start of the proto lets us
	// skip whatever we don't understand.
	if s.version >= 12 {
		s.pos = protoStart + protoSize
	}

	return
}

func Deserialise(b []byte) (d internal.Deserialised, err error) {
	s := &stream{
		data: b,
	}
	version := s.rByte()
	// fmt.Println("version", version)
	if version == 0 {
		return d, errors.New("the provided bytecode is an error message")
	}

	if version != expectedBytecodeVersion {
		return d, fmt.Errorf("%w: expected %d, got %d", errUnsupportedVersion, expectedBytecodeVersion, version)
	}

	s.version = version

	if typesVersion := s.rByte(); typesVersion != expectedTypesVersion {
		return d, fmt.Errorf("%w: expected %d, got %d", errUnsupportedTypesVersion, expectedTypesVersion, typesVersion)
	}

	// fmt.Println("Rest:", s.data[s.pos:])
	stringCount := s.rVarInt()
	// fmt.Println("String count:", stringCount)
	stringList := make([]string, stringCount)

	for i := range stringCount {
		stringList[i] = s.rString()
		// fmt.Println("String:", stringList[i])
	}

	// const userdataTypeLimit = 32

	// userdata type remapping table
	// for unknown userdata types, the entry will remap to common 'userdata' type
	// for idx := s.rByte(); idx != 0; idx = s.rByte() {
	// name := stringList[s.rVarInt()]

	// if idx-1 < userdataTypeLimit {}
	// }

	// (not used in VM, left unused)
	for s.rBool() {
		s.skipVarInt()
	}

	// fmt.Println("Rest:", s.data[s.pos:])
	protoCount := s.rVarInt()
	// fmt.Println("protos", protoCount)
	// fmt.Println("Rest:", s.data[s.pos:])
	protoList := make([]*internal.Proto, protoCount)

	for i := range protoCount {
		if protoList[i], err = s.readProto(stringList); err != nil {
			return d, fmt.Errorf("readProto %d: %w", i, err)
		}
		// fmt.Println("Proto:", protoList[i])
	}

	// fmt.Println("Rest:", s.data[s.pos:])
	mainProto := protoList[s.rVarInt()]
	mainProto.Dbgname = "(main)"

	return {
		MainProto: mainProto,
		ProtoList: protoList,
	}, s.checkEnd()
}
