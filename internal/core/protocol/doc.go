// Package protocol is the wire contract between qrelay servers and clients: message types, their encoding,
// the identities behind them and the negotiation of the protocol version. It opens no connection and runs no
// handshake; the packages that do build on it.
//
// Three layers share the encoding. Handshake messages authenticate a link between client and server or a
// stream between two clients. Frames carry the streams of a link. Control messages travel on the control
// stream. Numbers are big endian everywhere.
package protocol
