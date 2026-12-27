package main

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"
)

const version = "1.0.0"

var servers = []string{"time.cloudflare.com", "time.google.com", "ntp.ubuntu.com"}

type result struct {
	host  string
	delta time.Duration
	err   error
}

func decode(packet, nonce []byte) (time.Time, error) {
	if len(packet) < 48 || packet[0]&7 != 4 || packet[0]>>6 == 3 || (packet[0]>>3)&7 != 4 || packet[1] == 0 || packet[1] > 15 || !bytes.Equal(packet[24:32], nonce) || binary.BigEndian.Uint64(packet[40:48]) == 0 {
		return time.Time{}, fmt.Errorf("некорректный ответ NTP")
	}
	sec := int64(binary.BigEndian.Uint32(packet[40:44])) - 2208988800
	// Select the era without relying on the computer's broken clock.
	if sec < 1577836800 {
		sec += 1 << 32
	}
	if sec >= 4102444800 {
		return time.Time{}, fmt.Errorf("дата вне диапазона 2020–2099")
	}
	ns := (uint64(binary.BigEndian.Uint32(packet[44:48])) * 1000000000) >> 32
	return time.Unix(sec, int64(ns)), nil
}

func query(host string, base time.Time) (time.Duration, error) {
	deadline := time.Now().Add(5 * time.Second)
	d := net.Dialer{Deadline: deadline}
	c, e := d.Dial("udp4", net.JoinHostPort(host, "123"))
	if e != nil {
		return 0, e
	}
	defer c.Close()
	if e = c.SetDeadline(deadline); e != nil {
		return 0, e
	}
	var req [48]byte
	req[0] = 0x23
	if _, e = rand.Read(req[40:]); e != nil {
		return 0, e
	}
	start := time.Now()
	if _, e = c.Write(req[:]); e != nil {
		return 0, e
	}
	var buf [512]byte
	n, e := c.Read(buf[:])
	end := time.Now()
	if e != nil {
		return 0, e
	}
	stamp, e := decode(buf[:n], req[40:])
	if e != nil {
		return 0, e
	}
	rtt := end.Sub(start)
	if rtt > 2*time.Second {
		return 0, fmt.Errorf("слишком большая задержка")
	}
	return stamp.Add(rtt / 2).Sub(base.Add(end.Sub(base))), nil
}

func consensus(v []time.Duration) (time.Duration, error) {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	for i := 1; i < len(v); i++ {
		if v[i]-v[i-1] <= time.Second {
			if len(v) == 3 && v[2]-v[0] <= time.Second {
				return v[1], nil
			}
			return v[i-1] + (v[i]-v[i-1])/2, nil
		}
	}
	return 0, fmt.Errorf("нет двух согласованных ответов NTP. Проверь интернет, DNS и UDP 123. Часы не изменены")
}

func run(check, noRTC bool) error {
	if !check && os.Geteuid() != 0 {
		return fmt.Errorf("запусти sudo wcl-time или wcl-time --check для проверки")
	}
	base := time.Now()
	ch := make(chan result, len(servers))
	for _, host := range servers {
		go func(h string) { delta, err := query(h, base); ch <- result{h, delta, err} }(host)
	}
	var offsets []time.Duration
	for range servers {
		r := <-ch
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "%s — %v\n", r.host, r.err)
			continue
		}
		fmt.Printf("%s  %+.3f с\n", r.host, r.delta.Seconds())
		offsets = append(offsets, r.delta)
	}
	delta, err := consensus(offsets)
	if err != nil {
		return err
	}
	target := base.Add(time.Since(base) + delta)
	if check {
		fmt.Println("Сетевое время", target.Format("2006-01-02 15:04:05 MST -0700"))
		fmt.Println("Часы не изменены")
		return nil
	}
	tv := syscall.Timeval{Sec: target.Unix(), Usec: int64(target.Nanosecond() / 1000)}
	if err = syscall.Settimeofday(&tv); err != nil {
		return fmt.Errorf("не удалось установить системное время — %w", err)
	}
	fmt.Println("Системное время", time.Now().Format("2006-01-02 15:04:05 MST -0700"))
	if noRTC {
		return nil
	}
	mode := "--utc"
	if data, err := os.ReadFile("/etc/sysconfig/clock"); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			line, _, _ := strings.Cut(l, "#")
			if strings.TrimSpace(line) == "UTC=0" {
				mode = "--localtime"
			}
		}
	}
	cmd := exec.Command("hwclock", "--systohc", mode)
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("системное время выставлено, запись в аппаратные часы не удалась — %w", err)
	}
	fmt.Println("Аппаратные часы обновлены")
	return nil
}
func main() {
	os.Setenv("PATH", "/usr/sbin:/usr/bin:/sbin:/bin")
	check := flag.Bool("check", false, "показать сетевое время без изменения часов")
	noRTC := flag.Bool("no-rtc", false, "не записывать время в аппаратные часы")
	ver := flag.Bool("version", false, "показать версию")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *ver {
		fmt.Println("wcl-time", version)
		return
	}
	if err := run(*check, *noRTC); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
