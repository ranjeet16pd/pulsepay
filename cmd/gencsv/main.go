package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

func main() {
	rows := flag.Int("rows", 500000, "number of data rows to write")
	out := flag.String("out", "payouts.csv", "output CSV path, or - for stdout")
	recipient := flag.String("recipient", "acct_demo_a_recipient", "recipient account id for valid rows")
	flag.Parse()

	var dst io.Writer = os.Stdout
	var f *os.File
	if *out != "-" {
		var err error
		f, err = os.Create(*out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer f.Close()
		dst = f
	}
	bw := bufio.NewWriterSize(dst, 64*1024)
	cw := csv.NewWriter(bw)
	if err := cw.Write([]string{"external_ref", "recipient_account_id", "amount_cents", "updated_at"}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < *rows; i++ {
		ref := fmt.Sprintf("ref_%07d", i)
		rcpt := *recipient
		amount := int64(100 + i%1000)
		ts := base.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339)
		switch {
		case i%1000 == 100:
			ref = fmt.Sprintf("dup_%06d", i/1000)
			ts = base.Add(time.Duration(i/1000)*time.Hour + time.Hour).Format(time.RFC3339)
		case i%1000 == 101:
			ref = fmt.Sprintf("dup_%06d", i/1000)
			ts = base.Add(time.Duration(i/1000)*time.Hour - time.Hour).Format(time.RFC3339)
		case i%1000 == 102:
			ref = fmt.Sprintf("dup_%06d", i/1000)
			ts = base.Add(time.Duration(i/1000)*time.Hour + 2*time.Hour).Format(time.RFC3339)
		case i%5000 == 1:
			amount = 0
		case i%5000 == 2:
			amount = -500
		case i%5000 == 3:
			ts = "2026-13-45Tnot-a-timeZ"
		case i%5000 == 4:
			rcpt = "missing_recipient"
		case i%5000 == 5:
			ref = "bad ref!"
		}
		if err := cw.Write([]string{ref, rcpt, strconv.FormatInt(amount, 10), ts}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := bw.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %d rows to %s\n", *rows, *out)
}
