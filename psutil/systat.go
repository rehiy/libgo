package psutil

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

func Summary(withAddr bool) *SummaryStat {
	stat, _ := SummaryContext(context.Background(), withAddr, time.Second)
	return stat
}

// SummaryContext 采集系统概要信息，支持上下文取消与自定义 CPU 采样窗口。
// cpuInterval <= 0 时基于上一次采样做非阻塞差分计算；cpuInterval > 0 时等待该时长采样。
func SummaryContext(ctx context.Context, withAddr bool, cpuInterval time.Duration) (*SummaryStat, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	hi, _ := host.InfoWithContext(ctx)
	cl, _ := cpu.CountsWithContext(ctx, true)
	cc, _ := cpu.CountsWithContext(ctx, false)
	cp, _ := cpu.PercentWithContext(ctx, cpuInterval, false)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mv, _ := mem.VirtualMemoryWithContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	stat := &SummaryStat{
		CreateAt:     time.Now().Unix(),
		CPUCore:      cc,
		CPUCoreLogic: cl,
		CpuPercent:   cp,
	}
	if hi != nil {
		stat.HostId = hi.HostID
		stat.HostName = hi.Hostname
		stat.Uptime = hi.Uptime
		stat.OS = hi.OS
		stat.Platform = hi.Platform
		stat.KernelArch = hi.KernelArch
	}
	if mv != nil {
		stat.MemoryTotal = mv.Total
		stat.MemoryUsed = mv.Used
	}

	if withAddr {
		ipv4, ipv6 := PublicAddress(false)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stat.PublicIPv4 = ipv4
		stat.PublicIPv6 = ipv6
	}

	return stat, nil
}

func Detail(withAddr bool) *DetailStat {
	stat, _ := DetailContext(context.Background(), withAddr, time.Second)
	return stat
}

// DetailContext 采集系统详细信息，支持上下文取消与自定义 CPU 采样窗口。
// cpuInterval <= 0 时基于上一次采样做非阻塞差分计算；cpuInterval > 0 时等待该时长采样。
func DetailContext(ctx context.Context, withAddr bool, cpuInterval time.Duration) (*DetailStat, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ci, cpuErr := cpu.InfoWithContext(ctx)
	ni, _ := net.IOCountersWithContext(ctx, true)
	di, _ := disk.IOCountersWithContext(ctx)
	dp, _ := disk.PartitionsWithContext(ctx, false)
	sw, _ := mem.SwapMemoryWithContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 网络信息

	netInterface := []NetInterface{}
	netBytesRecv := uint64(0)
	netBytesSent := uint64(0)
	for _, nio := range ni {
		if nio.BytesRecv > 0 || nio.BytesSent > 0 {
			ift := NetInterface{
				Name:      nio.Name,
				BytesRecv: nio.BytesRecv,
				BytesSent: nio.BytesSent,
				Dropin:    nio.Dropin,
				Dropout:   nio.Dropout,
			}
			if withAddr {
				ift.Ipv4List, ift.Ipv6List = InterfaceAddrs(nio.Name)
			}
			netInterface = append(netInterface, ift)
		}
		netBytesRecv += nio.BytesRecv
		netBytesSent += nio.BytesSent
	}

	// 硬盘信息

	diskPartition := []DiskPartition{}
	diskTotaled := ","
	diskTotal := uint64(0)
	diskUsed := uint64(0)
	for _, dpi := range dp {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		du, _ := disk.UsageWithContext(ctx, dpi.Mountpoint)
		if du == nil {
			continue
		}
		if du.Total > 0 || du.Used > 0 {
			diskPartition = append(diskPartition, DiskPartition{
				dpi.Device,
				dpi.Mountpoint, dpi.Fstype,
				du.Total, du.Used,
			})
		}
		if !strings.Contains(diskTotaled, dpi.Device) {
			diskTotaled += dpi.Device + ","
			diskTotal += du.Total
			diskUsed += du.Used
		}
	}

	// 硬盘 IO 信息

	diskReadBytes := uint64(0)
	diskWriteBytes := uint64(0)
	for _, dio := range di {
		diskReadBytes += dio.ReadBytes
		diskWriteBytes += dio.WriteBytes
	}

	// 汇总信息

	summary, err := SummaryContext(ctx, withAddr, cpuInterval)
	if err != nil {
		return nil, err
	}
	cpuStat, _ := buildCPUStat(ci, summary.CPUCore, summary.CPUCoreLogic, runtime.GOOS)
	if cpuErr != nil {
		cpuStat.Packages = nil
	}
	var swapTotal, swapUsed uint64
	if sw != nil {
		swapTotal = sw.Total
		swapUsed = sw.Used
	}
	return &DetailStat{
		SummaryStat:  summary,
		CPU:          cpuStat,
		NetInterface: netInterface, NetBytesRecv: netBytesRecv, NetBytesSent: netBytesSent,
		DiskPartition: diskPartition, DiskTotal: diskTotal, DiskUsed: diskUsed,
		DiskReadBytes: diskReadBytes, DiskWriteBytes: diskWriteBytes,
		SwapTotal: swapTotal, SwapUsed: swapUsed,
	}, nil
}
