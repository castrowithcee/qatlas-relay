package protocol

import (
	"encoding/binary"
	"fmt"
)

// MaxName bounds the names people give: persons, machines, services and the relay, in bytes.
const MaxName = 64

// Type is the 2 byte number in front of every encoded message.
type Type uint16

// Handshake messages, control messages and the message inside FrameOpen. Numbers are never reused.
const (
	TypeHello      Type = 1
	TypeHelloReply Type = 2
	TypeAuth       Type = 3
	TypeReject     Type = 4

	TypeOpenService Type = 64

	TypeOK             Type = 128
	TypeFailed         Type = 129
	TypeWelcome        Type = 130
	TypeJoin           Type = 131
	TypeJoined         Type = 132
	TypeSynced         Type = 133
	TypeMemberSeen     Type = 134
	TypeMemberGone     Type = 135
	TypeMachineSeen    Type = 136
	TypeMachineGone    Type = 137
	TypeServices       Type = 138
	TypeGrantPut       Type = 139
	TypeGrantSeen      Type = 140
	TypeGrantRevoke    Type = 141
	TypeGrantGone      Type = 142
	TypeEndorseRequest Type = 143
	TypeEndorse        Type = 144
	TypeLeave          Type = 145
	TypeGroupSeen      Type = 146
	TypeGroupGone      Type = 147
	TypeAccessAsk      Type = 148
	TypeAccessEnd      Type = 149
	TypeAccessSeen     Type = 150
	TypeAccessGone     Type = 151
)

// Message is everything Encode accepts and Decode returns.
type Message interface {
	message
	Type() Type
}

// messages makes an empty message for every type. since names those that version 1 does not have.
var messages = map[Type]func() Message{
	TypeHello:          func() Message { return new(Hello) },
	TypeHelloReply:     func() Message { return new(HelloReply) },
	TypeAuth:           func() Message { return new(Auth) },
	TypeReject:         func() Message { return new(Reject) },
	TypeOpenService:    func() Message { return new(OpenService) },
	TypeOK:             func() Message { return new(OK) },
	TypeFailed:         func() Message { return new(Failed) },
	TypeWelcome:        func() Message { return new(Welcome) },
	TypeJoin:           func() Message { return new(Join) },
	TypeJoined:         func() Message { return new(Joined) },
	TypeSynced:         func() Message { return new(Synced) },
	TypeMemberSeen:     func() Message { return new(MemberSeen) },
	TypeMemberGone:     func() Message { return new(MemberGone) },
	TypeMachineSeen:    func() Message { return new(MachineSeen) },
	TypeMachineGone:    func() Message { return new(MachineGone) },
	TypeServices:       func() Message { return new(Services) },
	TypeGrantPut:       func() Message { return new(GrantPut) },
	TypeGrantSeen:      func() Message { return new(GrantSeen) },
	TypeGrantRevoke:    func() Message { return new(GrantRevoke) },
	TypeGrantGone:      func() Message { return new(GrantGone) },
	TypeEndorseRequest: func() Message { return new(EndorseRequest) },
	TypeEndorse:        func() Message { return new(Endorse) },
	TypeLeave:          func() Message { return new(Leave) },
	TypeGroupSeen:      func() Message { return new(GroupSeen) },
	TypeGroupGone:      func() Message { return new(GroupGone) },
	TypeAccessAsk:      func() Message { return new(AccessAsk) },
	TypeAccessEnd:      func() Message { return new(AccessEnd) },
	TypeAccessSeen:     func() Message { return new(AccessSeen) },
	TypeAccessGone:     func() Message { return new(AccessGone) },
}

// since has the first version of every message that came after version 1.
var since = map[Type]Version{TypeAccessAsk: 2, TypeAccessEnd: 2, TypeAccessSeen: 2, TypeAccessGone: 2}

// Since returns the first version that has messages of type t. On a connection with an earlier one nobody sends them.
func Since(t Type) Version { return max(1, since[t]) }

// UnknownTypeError reports a well framed message of a type this build does not know. On the control stream the
// receiver answers a request with CodeUnsupported and ignores everything else; elsewhere it is an error.
type UnknownTypeError struct {
	Type Type
}

func (e *UnknownTypeError) Error() string { return fmt.Sprintf("unknown message type %d", e.Type) }

// Encode returns the type of the message followed by its fields.
func Encode(m Message) ([]byte, error) {
	body, err := encodeFields(m)
	if err != nil {
		return nil, fmt.Errorf("message type %d: %w", m.Type(), err)
	}
	return append(binary.BigEndian.AppendUint16(nil, uint16(m.Type())), body...), nil
}

// Decode returns a pointer to the decoded message, or *UnknownTypeError.
func Decode(data []byte) (Message, error) {
	if len(data) < 2 {
		return nil, fmt.Errorf("%w: message of %d bytes", ErrMalformed, len(data))
	}
	t := Type(binary.BigEndian.Uint16(data))
	make, ok := messages[t]
	if !ok {
		return nil, &UnknownTypeError{Type: t}
	}
	m := make()
	if err := decodeFields(m, data[2:]); err != nil {
		return nil, fmt.Errorf("message type %d: %w", t, err)
	}
	return m, nil
}
