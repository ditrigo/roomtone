// Package audio measures originals without writing tags or transcoded copies.
package audio

import (
	"bufio"
	"context"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Blocks counts 400 ms K-weighted windows every 100 ms in tenths of a LU.
// Adding two histograms preserves the relative gate for the combined programme.
type Analysis struct {
	Blocks     map[int]int `json:"blocks"`
	Peak       float64     `json:"peak"`
	Brightness float64     `json:"brightness"`
	Motion     float64     `json:"motion"`
}

func Measure(ctx context.Context, file *os.File) (Analysis, error) {
	// Probe audio containers by content. Playlist and network demuxers are excluded.
	const containers = "aac,ac3,aiff,ape,asf,au,caf,dff,dsf,dts,eac3,flac,matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,mp3,mpc,mpc8,ogg,oma,tta,w64,wav,wv"
	const filter = "aresample=48000,apad=whole_dur=0.4,ebur128=metadata=1:peak=true,astats=metadata=1:reset=1:measure_perchannel=Zero_crossings_rate:measure_overall=none,ametadata=mode=print:file=-"
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-threads", "1", "-filter_threads", "1", "-protocol_whitelist", "file",
		"-format_whitelist", containers, "-i", "/proc/self/fd/3", "-map", "0:a:0", "-af", filter, "-f", "null", "-")
	cmd.ExtraFiles = []*os.File{file}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Analysis{}, err
	}
	if err := cmd.Start(); err != nil {
		return Analysis{}, err
	}
	stats, err := readBlocks(out)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	runErr := cmd.Wait()
	if err != nil {
		return stats, err
	}
	return stats, runErr
}

func readBlocks(src io.Reader) (Analysis, error) {
	result := Analysis{Blocks: make(map[int]int)}
	lines := bufio.NewScanner(src)
	var count, transitions, crossings int
	var prev float64
	for lines.Scan() {
		key, value, ok := strings.Cut(lines.Text(), "=")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		switch {
		case key == "lavfi.r128.M":
			if v < -70 {
				continue
			}
			result.Blocks[int(math.Round(v*10))]++
			if count != 0 {
				result.Motion += math.Min(20, math.Abs(v-prev))
				transitions++
			}
			prev = v
			count++
		case key == "lavfi.r128.true_peak":
			result.Peak = math.Max(result.Peak, v)
		case strings.HasPrefix(key, "lavfi.astats.") && strings.HasSuffix(key, ".Zero_crossings_rate"):
			result.Brightness += v
			crossings++
		}
	}
	if transitions > 0 {
		result.Motion /= float64(transitions)
	}
	if crossings > 0 {
		result.Brightness /= float64(crossings)
	}
	return result, lines.Err()
}

func (a *Analysis) Merge(other Analysis) {
	if a.Blocks == nil {
		a.Blocks = make(map[int]int)
	}
	for bin, count := range other.Blocks {
		a.Blocks[bin] += count
	}
	a.Peak = math.Max(a.Peak, other.Peak)
}

func (a Analysis) Integrated() (float64, bool) {
	energy := func(gate float64) float64 {
		var sum float64
		var n int
		for bin, count := range a.Blocks {
			l := float64(bin) / 10
			if l >= gate {
				sum += float64(count) * math.Pow(10, l/10)
				n += count
			}
		}
		if n == 0 {
			return math.Inf(-1)
		}
		return 10 * math.Log10(sum/float64(n))
	}
	level := energy(math.Max(-70, energy(-70)-10))
	return level, !math.IsInf(level, -1)
}

func (a Analysis) Gain() float64 {
	level, ok := a.Integrated()
	if !ok {
		return 0
	}
	gain := -14 - level
	if a.Peak > 0 {
		gain = math.Min(gain, -1-20*math.Log10(a.Peak))
	}
	return math.Round(gain*100) / 100
}
