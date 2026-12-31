package server

import (
	"errors"
	"io"
)

// maxHello is more than any TLS library sends or takes.
const maxHello = 256 << 10

// hello reads the first message of a TLS client, which may come in many pieces, and gives back all that it read and the names of the server
// that stand in it. Without an error the connection goes on after what was read.
//
// The names are all that is judged by it. A connection that is no TLS, names no server or cannot be read has none and passes, and so do the
// name inside an encrypted ClientHello, the certificate that comes back and whatever is asked for inside the connection: nobody sees these here.
func hello(r io.Reader) (read []byte, names []string, err error) {
	take := func(n int) []byte {
		if err != nil {
			return nil
		}
		at := len(read)
		read = append(read, make([]byte, n)...)
		n, err = io.ReadFull(r, read[at:])
		read = read[:at+n]
		return read[at:]
	}
	var msg []byte
	for size := 4; len(msg) < size; {
		if kind := take(1); err != nil || kind[0] != 22 { // no handshake
			return read, nil, err
		}
		head := take(4)
		if err != nil {
			return read, nil, err
		}
		n := int(head[2])<<8 | int(head[3])
		if n == 0 { // not allowed in a handshake
			return read, nil, nil
		}
		msg = append(msg, take(n)...)
		if err != nil || msg[0] != 1 { // no ClientHello
			return read, nil, err
		}
		if len(msg) >= 4 {
			size = 4 + int(msg[1])<<16 + int(msg[2])<<8 + int(msg[3])
		}
		if size > maxHello {
			return read, nil, errors.New("the first message of a TLS client is too long")
		}
	}
	size := 4 + int(msg[1])<<16 + int(msg[2])<<8 + int(msg[3])
	return read, serverNames(msg[4:size]), nil
}

// serverNames finds them in the body of a ClientHello (RFC 8446, 4.1.2, and RFC 6066, 3).
func serverNames(b []byte) (names []string) {
	cut := func(from *[]byte, width int) (part []byte) { // one part that says its length first
		n := 0
		for i := range width {
			if i >= len(*from) {
				*from = nil
				return nil
			}
			n = n<<8 | int((*from)[i])
		}
		if n > len(*from)-width {
			*from = nil
			return nil
		}
		part, *from = (*from)[width:width+n], (*from)[width+n:]
		return part
	}
	if len(b) < 34 { // version and random
		return nil
	}
	b = b[34:]
	cut(&b, 1) // session
	cut(&b, 2) // ciphers
	cut(&b, 1) // compression
	for all := cut(&b, 2); len(all) > 2; {
		kind := int(all[0])<<8 | int(all[1])
		all = all[2:]
		if ext := cut(&all, 2); kind == 0 { // server_name
			for list := cut(&ext, 2); len(list) > 1; {
				list = list[1:] // the only kind there is: a host
				if n := cut(&list, 2); len(n) > 0 {
					names = append(names, string(n))
				}
			}
		}
	}
	return names
}
