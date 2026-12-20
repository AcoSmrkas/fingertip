package proc

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/miekg/dns"
)

// chainStatus is what hnsd reports about its chain.
type chainStatus struct {
	height   uint64
	progress float64
	synced   bool
}

var errIncompleteStatus = errors.New("incomplete chain status")

// queryChainStatus asks hnsd for its chain status. hnsd (2.0 and later) answers
// on its root server address with TXT records of class HS.
func queryChainStatus(rootAddr string) (status chainStatus, err error) {
	msg := new(dns.Msg)
	msg.SetQuestion("chain.hnsd.", dns.TypeTXT)
	msg.Question[0].Qclass = dns.ClassHESIOD

	client := &dns.Client{Timeout: time.Second}
	res, _, err := client.Exchange(msg, rootAddr)
	if err != nil {
		return status, err
	}

	found := 0
	for _, rr := range res.Answer {
		txt, ok := rr.(*dns.TXT)
		if !ok || len(txt.Txt) == 0 {
			continue
		}

		switch txt.Hdr.Name {
		case "height.tip.chain.hnsd.":
			status.height, err = strconv.ParseUint(txt.Txt[0], 10, 64)
		case "progress.chain.hnsd.":
			status.progress, err = strconv.ParseFloat(txt.Txt[0], 64)
		case "synced.chain.hnsd.":
			status.synced, err = strconv.ParseBool(txt.Txt[0])
		default:
			continue
		}
		if err != nil {
			return chainStatus{}, fmt.Errorf("bad %s: %v", txt.Hdr.Name, err)
		}
		found++
	}

	if found != 3 {
		return chainStatus{}, errIncompleteStatus
	}
	return status, nil
}
