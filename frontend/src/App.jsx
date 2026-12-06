import React, { useState, useEffect, useRef, useCallback } from 'react'
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  BarElement,
  Title,
  Tooltip,
  Legend,
} from 'chart.js'
import { Bar } from 'react-chartjs-2'
import './App.css'

ChartJS.register(
  CategoryScale,
  LinearScale,
  BarElement,
  Title,
  Tooltip,
  Legend
)

function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return '0 Bytes'
  const k = 1024
  const sizes = ['Bytes', 'KB', 'MB', 'GB', 'TB', 'PB']
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1)
  return Math.round(bytes / Math.pow(k, i) * 100) / 100 + ' ' + sizes[i]
}

function formatDuration(ms) {
  const s = Math.max(0, Math.floor(ms / 1000))
  const m = Math.floor(s / 60)
  const r = s % 60
  return m > 0 ? `${m}m ${String(r).padStart(2, '0')}s` : `${r}s`
}

const formatCount = (n) => (n || 0).toLocaleString()

// How long without any server event before we warn the connection may be stuck.
const CONN_STALL_MS = 10000
// How long the file counter may stand still before we say the filesystem is slow.
const FS_SLOW_MS = 15000
// When an item counts as "large" for the UI badge.
const LARGE_ITEM_MS = 8000

const DIR_COLOR = 'rgba(54, 162, 235, 0.7)'
const FILE_COLOR = 'rgba(75, 192, 192, 0.7)'
const LIVE_COLOR = 'rgba(240, 173, 78, 0.75)'

function App() {
  const [currentPath, setCurrentPath] = useState('/data')
  const [pathHistory, setPathHistory] = useState(['/data'])
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null) // fatal: nothing to show
  const [notice, setNotice] = useState(null) // non-fatal banner over partial results
  const [progress, setProgress] = useState({ current: 0, total: 0 })
  const [streamingEnabled, setStreamingEnabled] = useState(true)
  const [refreshKey, setRefreshKey] = useState(0)

  // Live scan state (streaming mode only)
  const [entries, setEntries] = useState([])
  const [scanStatus, setScanStatus] = useState(null)
  const [startedAt, setStartedAt] = useState(null)
  const [lastEventAt, setLastEventAt] = useState(null)
  const [lastFileChangeAt, setLastFileChangeAt] = useState(null)
  const [timeoutSeconds, setTimeoutSeconds] = useState(null)
  const [now, setNow] = useState(Date.now())

  const eventSourceRef = useRef(null)
  const lastFilesRef = useRef(-1)
  // Mirror of `data` for event handlers, which would otherwise see a stale closure.
  const dataRef = useRef(null)
  useEffect(() => {
    dataRef.current = data
  }, [data])
  const hasPartial = () => !!(dataRef.current && dataRef.current.items && dataRef.current.items.length > 0)

  // Explicit Refresh/Rescan bypasses the server's size cache; navigation reuses it.
  const freshRef = useRef(false)
  const refresh = useCallback(() => {
    freshRef.current = true
    setRefreshKey((k) => k + 1)
  }, [])

  const navigateTo = (path) => {
    setCurrentPath(path)
    setPathHistory((h) => [...h, path])
  }

  const resetScanState = () => {
    setLoading(true)
    setError(null)
    setNotice(null)
    setData(null)
    dataRef.current = null
    setEntries([])
    setScanStatus(null)
    setProgress({ current: 0, total: 0 })
    const t = Date.now()
    setStartedAt(t)
    setLastEventAt(t)
    setLastFileChangeAt(t)
    setTimeoutSeconds(null)
    lastFilesRef.current = -1
  }

  const cancelScan = () => {
    if (eventSourceRef.current) {
      eventSourceRef.current.close()
      eventSourceRef.current = null
    }
    setLoading(false)
    setScanStatus(null)
    setNotice({ kind: 'warn', text: 'Scan cancelled. Showing the items sized so far; totals are incomplete.' })
  }

  // One scan per (path, mode, refresh). The cleanup closes the previous EventSource,
  // so navigating away or refreshing mid-scan never leaves an orphaned stream.
  useEffect(() => {
    resetScanState()
    const freshParam = freshRef.current ? '&fresh=1' : ''
    freshRef.current = false

    if (!streamingEnabled) {
      let cancelled = false
      const controller = new AbortController()
      const timeoutId = setTimeout(() => controller.abort(), 16 * 60 * 1000)
      fetch(`/api/analyze?path=${encodeURIComponent(currentPath)}${freshParam}`, { signal: controller.signal })
        .then(async (response) => {
          if (!response.ok) {
            const errorText = await response.text()
            throw new Error(errorText || `HTTP error! status: ${response.status}`)
          }
          return response.json()
        })
        .then((result) => {
          if (!cancelled) setData(result)
        })
        .catch((err) => {
          if (cancelled) return
          setError(err.name === 'AbortError'
            ? 'Request timeout: Directory is too large. Try analyzing a subdirectory.'
            : err.message)
        })
        .finally(() => {
          clearTimeout(timeoutId)
          if (!cancelled) setLoading(false)
        })
      return () => {
        cancelled = true
        clearTimeout(timeoutId)
        controller.abort()
      }
    }

    const es = new EventSource(`/api/analyze-stream?path=${encodeURIComponent(currentPath)}${freshParam}`)
    eventSourceRef.current = es
    let finished = false

    es.onmessage = (event) => {
      let update
      try {
        update = JSON.parse(event.data)
      } catch (err) {
        console.error('Error parsing SSE data:', err)
        return
      }
      const t = Date.now()
      setLastEventAt(t)

      switch (update.type) {
        case 'start':
          setEntries(update.entries || [])
          setProgress({ current: 0, total: update.total || 0 })
          setTimeoutSeconds(update.timeoutSeconds || null)
          if (update.analysis) setData(update.analysis)
          break
        case 'scanning': {
          const s = update.scan
          setScanStatus(s)
          setProgress({ current: update.progress || 0, total: update.total || 0 })
          if (s && s.filesScanned !== lastFilesRef.current) {
            lastFilesRef.current = s.filesScanned
            setLastFileChangeAt(t)
          }
          break
        }
        case 'progress':
          setProgress({ current: update.progress, total: update.total })
          if (update.analysis) setData(update.analysis)
          // The item just finished; the next "scanning" tick (if any) names the new one.
          setScanStatus(null)
          lastFilesRef.current = -1
          setLastFileChangeAt(t)
          break
        case 'complete':
          finished = true
          if (update.analysis) setData(update.analysis)
          setScanStatus(null)
          setLoading(false)
          es.close()
          eventSourceRef.current = null
          break
        case 'error':
          finished = true
          setScanStatus(null)
          setLoading(false)
          es.close()
          eventSourceRef.current = null
          if (update.partial && update.analysis) {
            setData(update.analysis)
            setNotice({ kind: 'warn', text: update.message })
          } else if (hasPartial()) {
            setNotice({ kind: 'error', text: update.message })
          } else {
            setError(update.message)
          }
          break
        default:
          break
      }
    }

    es.onerror = () => {
      if (finished) return
      // EventSource would silently reconnect and restart the whole scan; stop instead.
      es.close()
      eventSourceRef.current = null
      setScanStatus(null)
      setLoading(false)
      if (hasPartial()) {
        setNotice({ kind: 'error', text: 'Connection to the server was lost mid-scan. Showing partial results.' })
      } else {
        setError('Connection to the server was lost before any results arrived.')
      }
    }

    return () => {
      finished = true
      es.close()
      if (eventSourceRef.current === es) eventSourceRef.current = null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [currentPath, streamingEnabled, refreshKey])

  // Tick once a second while scanning so elapsed times and stall warnings stay live.
  useEffect(() => {
    if (!loading) return
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [loading])

  const handleBarClick = (event, elements) => {
    if (elements.length > 0 && data) {
      const item = top[elements[0].index]
      if (item && item.isDir && !item.live) navigateTo(item.path)
    }
  }

  const handleGoBack = () => {
    if (pathHistory.length > 1) {
      const newHistory = pathHistory.slice(0, -1)
      setPathHistory(newHistory)
      setCurrentPath(newHistory[newHistory.length - 1])
    }
  }

  const handleGoToPath = (index) => {
    const newHistory = pathHistory.slice(0, index + 1)
    setPathHistory(newHistory)
    setCurrentPath(newHistory[newHistory.length - 1])
  }

  if (error && !(data && data.items && data.items.length > 0)) {
    return (
      <div className="container">
        <div className="error">
          <h3>⚠️ Error Occurred</h3>
          <p>{error}</p>
          <div className="error-actions">
            <button onClick={refresh} className="retry-btn">🔄 Retry</button>
            <button onClick={handleGoBack} className="back-btn" disabled={pathHistory.length <= 1}>
              ← Go Back
            </button>
            <button onClick={() => setStreamingEnabled(!streamingEnabled)} className="streaming-toggle">
              {streamingEnabled ? 'Try Standard Mode' : 'Try Streaming Mode'}
            </button>
          </div>
          <details className="error-details">
            <summary>Troubleshooting Tips</summary>
            <ul>
              <li>Check if the directory still exists and is accessible</li>
              <li>Verify network connection (for network drives)</li>
              <li>Try analyzing a parent or subdirectory</li>
              <li>Switch between Streaming and Standard modes</li>
              <li>Check backend logs: <code>docker logs disk-analyzer-backend</code></li>
            </ul>
          </details>
        </div>
      </div>
    )
  }

  const items = (data && data.items) || []
  const totalSize = (data && data.totalSize) || 0
  const doneNames = new Set(items.map((i) => i.name))
  const pending = loading
    ? entries.filter((e) => !doneNames.has(e.name) && (!scanStatus || e.name !== scanStatus.name))
    : []

  const elapsedMs = startedAt ? now - startedAt : 0
  const connStalled = loading && lastEventAt && now - lastEventAt > CONN_STALL_MS
  const fsSlow = loading && scanStatus && lastFileChangeAt && now - lastFileChangeAt > FS_SLOW_MS
  const isLargeItem = scanStatus && scanStatus.elapsedMs > LARGE_ITEM_MS
  const filesPerSec = scanStatus && scanStatus.elapsedMs > 0
    ? Math.round(scanStatus.filesScanned / (scanStatus.elapsedMs / 1000))
    : 0
  const pct = progress.total > 0 ? (progress.current / progress.total) * 100 : 0
  const itemPct = scanStatus && scanStatus.estimateBytes > 0
    ? Math.min(99, (scanStatus.bytesScanned / scanStatus.estimateBytes) * 100)
    : null
  const children = (scanStatus && scanStatus.children) || []
  const childMax = children.reduce((m, c) => Math.max(m, c.size), 0)
  const cachedTimes = items.filter((i) => i.cachedAt).map((i) => i.cachedAt)
  const oldestCache = cachedTimes.length ? Math.min(...cachedTimes) : null

  // While a directory is being walked, show it in the chart as a growing amber bar.
  const chartItems = scanStatus
    ? [...items, { name: `${scanStatus.name} (scanning…)`, size: scanStatus.bytesScanned, isDir: true, live: true }]
        .sort((a, b) => b.size - a.size)
    : items
  const top = chartItems.slice(0, 20)
  const chartData = {
    labels: top.map((item) => item.name),
    datasets: [
      {
        label: 'Size',
        data: top.map((item) => item.size),
        backgroundColor: top.map((item) => (item.live ? LIVE_COLOR : item.isDir ? DIR_COLOR : FILE_COLOR)),
        borderColor: top.map((item) => (item.live ? 'rgba(240, 173, 78, 1)' : item.isDir ? 'rgba(54, 162, 235, 1)' : 'rgba(75, 192, 192, 1)')),
        borderWidth: 1,
      },
    ],
  }

  const options = {
    responsive: true,
    maintainAspectRatio: false,
    onClick: handleBarClick,
    // Live updates arrive several times a second; animating each one makes the chart jitter.
    animation: loading ? false : { duration: 300 },
    plugins: {
      legend: { display: false },
      title: {
        display: true,
        text: loading
          ? 'Largest items so far (live, still scanning)'
          : 'Top 20 Largest Items (Click on directories to drill down)',
        font: { size: 16 },
      },
      tooltip: {
        callbacks: {
          label: function (context) {
            const item = top[context.dataIndex]
            if (item.live) return [`Found so far: ${formatBytes(context.parsed.y)}`, 'Still scanning']
            return [`Size: ${formatBytes(context.parsed.y)}`, `Type: ${item.isDir ? 'Directory' : 'File'}`]
          },
        },
      },
    },
    scales: {
      y: { beginAtZero: true, ticks: { callback: (value) => formatBytes(value) } },
      x: { ticks: { maxRotation: 45, minRotation: 45 } },
    },
  }

  return (
    <div className="container">
      <header className="header">
        <h1>Disk Space Analyzer</h1>
        <div className="breadcrumb">
          {pathHistory.map((path, index) => (
            <span key={index}>
              <button className="breadcrumb-btn" onClick={() => handleGoToPath(index)}>
                {path === '/data' ? 'Root' : path.split('/').pop()}
              </button>
              {index < pathHistory.length - 1 && ' / '}
            </span>
          ))}
        </div>
        <div className="controls">
          <button onClick={handleGoBack} disabled={pathHistory.length <= 1} className="back-btn">
            ← Back
          </button>
          {loading && streamingEnabled ? (
            <button onClick={cancelScan} className="cancel-btn">■ Stop scan</button>
          ) : (
            <button onClick={refresh} className="refresh-btn" disabled={loading}>Refresh</button>
          )}
          <button
            onClick={() => setStreamingEnabled(!streamingEnabled)}
            className={`streaming-toggle ${streamingEnabled ? 'active' : ''}`}
            title={streamingEnabled ? 'Live mode: results appear as each item is sized' : 'Standard mode: wait for the complete result'}
          >
            {streamingEnabled ? '⚡ Live mode' : '📊 Standard mode'}
          </button>
        </div>

        {notice && (
          <div className={`notice notice-${notice.kind}`}>
            <span>{notice.kind === 'error' ? '⚠️' : 'ℹ️'} {notice.text}</span>
            <button onClick={refresh} className="retry-btn">🔄 Rescan</button>
          </div>
        )}

        {loading && (
          <div className={`scan-panel ${isLargeItem ? 'scan-panel-large' : ''}`} aria-live="polite">
            <div className="scan-panel-head">
              <span className="scan-pulse" />
              <strong>Scanning {currentPath === '/data' ? 'Root' : currentPath.split('/').pop()}</strong>
              <span className="scan-elapsed">
                {formatDuration(elapsedMs)}
                {timeoutSeconds ? ` / limit ${formatDuration(timeoutSeconds * 1000)}` : ''}
              </span>
            </div>

            {streamingEnabled ? (
              <>
                <div className="progress-bar">
                  <div className="progress-fill" style={{ width: `${Math.max(pct, 2)}%` }} />
                </div>
                <p className="progress-text">
                  {progress.total > 0
                    ? `${progress.current} of ${progress.total} items sized (${Math.round(pct)}%)`
                    : 'Listing directory…'}
                </p>

                {scanStatus && (
                  <div className="scan-current">
                    <div className="scan-current-title">
                      <span>📁 <strong>{scanStatus.name}</strong></span>
                      {isLargeItem && <span className="badge badge-large">Large directory</span>}
                      {scanStatus.onMount && <span className="badge badge-mount">Network / mounted drive</span>}
                    </div>
                    <div className="scan-metrics">
                      <div><span className="metric-value">{formatCount(scanStatus.filesScanned)}</span><span className="metric-label">files counted</span></div>
                      <div><span className="metric-value">{formatBytes(scanStatus.bytesScanned)}</span><span className="metric-label">found so far</span></div>
                      <div><span className="metric-value">{formatCount(filesPerSec)}/s</span><span className="metric-label">files per second</span></div>
                      <div><span className="metric-value">{formatDuration(scanStatus.elapsedMs)}</span><span className="metric-label">on this item</span></div>
                    </div>
                    <div className="item-progress">
                      {itemPct !== null ? (
                        <>
                          <div className="item-progress-bar">
                            <div className="item-progress-fill" style={{ width: `${itemPct}%` }} />
                          </div>
                          <span className="item-progress-text">
                            ~{Math.round(itemPct)}% of {formatBytes(scanStatus.estimateBytes)} (size at last scan)
                          </span>
                        </>
                      ) : (
                        <>
                          <div className="item-progress-bar indeterminate"><div className="item-progress-fill" /></div>
                          <span className="item-progress-text">
                            First scan of this folder, so there's no estimate yet
                            {scanStatus.childrenTotal > 0 ? ` · ${scanStatus.childrenDone} of ${scanStatus.childrenTotal} subfolders done` : ''}
                          </span>
                        </>
                      )}
                    </div>
                    <div className="scan-path" title={scanStatus.currentDir}>
                      <span className="scan-path-label">in</span> <code>{scanStatus.currentDir}</code>
                    </div>
                    {children.length > 0 && (
                      <div className="child-breakdown">
                        <div className="child-breakdown-title">
                          Inside {scanStatus.name}
                          {scanStatus.childrenTotal > 0 && (
                            <span> · {scanStatus.childrenDone}/{scanStatus.childrenTotal} done</span>
                          )}
                        </div>
                        {children.map((c) => (
                          <div key={c.name} className={`child-row ${c.done ? 'child-done' : 'child-active'}`}>
                            <span className="child-name" title={c.name}>
                              {c.done ? '✓' : <span className="scan-pulse scan-pulse-sm" />} {c.name}
                            </span>
                            <div className="child-bar">
                              <div className="child-bar-fill" style={{ width: `${childMax > 0 ? Math.max(1, (c.size / childMax) * 100) : 0}%` }} />
                            </div>
                            <span className="child-size">{formatBytes(c.size)}</span>
                          </div>
                        ))}
                      </div>
                    )}
                    {isLargeItem && (
                      <p className="scan-hint">
                        Every file in this directory has to be counted
                        {scanStatus.onMount ? ' over the network' : ''}, which can take several minutes for
                        multi-terabyte drives. The counters above show it is still working.
                      </p>
                    )}
                  </div>
                )}

                {connStalled && (
                  <p className="scan-warn">
                    ⏳ No update from the server for {formatDuration(now - lastEventAt)}. The connection may be stalled.
                  </p>
                )}
                {!connStalled && fsSlow && (
                  <p className="scan-warn">
                    🐢 No new files counted for {formatDuration(now - lastFileChangeAt)}. The drive is slow to respond; the scan is still running.
                  </p>
                )}
              </>
            ) : (
              <p className="loading-hint">Standard mode waits for the complete result; large directories may take several minutes.</p>
            )}
          </div>
        )}

        {data && (
          <div className="stats">
            <p>Current Path: <strong>{currentPath}</strong></p>
            <p>Total Size: <strong>{formatBytes(totalSize)}</strong>{loading && <span className="info-text"> (so far)</span>}</p>
            <p>Items: <strong>{items.length}{loading && progress.total > 0 ? ` / ${progress.total}` : ''}</strong></p>
            {!loading && oldestCache && (
              <p className="cache-note">
                ♻️ Some folder sizes are reused from a scan {formatDuration(Date.now() - oldestCache)} ago.{' '}
                <button className="link-btn" onClick={refresh}>Rescan live</button>
              </p>
            )}
            {data.truncated && (
              <p style={{ color: '#ff6b6b', fontWeight: 'bold' }}>
                ⚠ Directory has more than 10,000 items. Results truncated.
              </p>
            )}
          </div>
        )}

        {data && data.totalDiskSpace > 0 && (
          <div className="disk-stats">
            <h3>Disk Information {data.hasMountPoints && <span className="mount-indicator">📁 Multiple Filesystems</span>}</h3>
            <p>Total Disk Space: <strong>{formatBytes(data.totalDiskSpace)}</strong>{data.hasMountPoints && <span className="info-text"> (this disk + {data.mountPoints.length} mounted volume{data.mountPoints.length > 1 ? 's' : ''})</span>}</p>
            <p>Free Disk Space: <strong>{formatBytes(data.freeDiskSpace)}</strong></p>
            <p>Current Directory Usage: <strong>{(data.usedPercentage || 0).toFixed(2)}%</strong> of total disk</p>
            <div className="usage-bar">
              <div className="usage-fill" style={{ width: `${Math.min(data.usedPercentage || 0, 100)}%` }}>
                {data.usedPercentage >= 5 && `${data.usedPercentage.toFixed(2)}%`}
              </div>
            </div>

            {data.hasMountPoints && data.mountPoints && data.mountPoints.length > 0 && (
              <div className="mount-points">
                <h4>Mounted volumes</h4>
                <div className="mount-points-list">
                  {data.mountPoints.map((mp, index) => (
                    <div key={index} className="mount-point">
                      <div className="mount-point-header">
                        <span className="mount-icon">{mp.network ? '🌐' : '💽'}</span>
                        <strong>{mp.label || mp.path.split('/').pop()}</strong>
                        <span className="mount-path">{mp.fsType}{mp.network ? ' · network' : ''}</span>
                      </div>
                      <div className="mount-point-stats">
                        <span>Total: {formatBytes(mp.totalSpace)}</span>
                        <span>Free: {formatBytes(mp.freeSpace)}</span>
                        <span>Used: {mp.usedPercentage.toFixed(1)}%</span>
                      </div>
                      <div className="mount-usage-bar">
                        <div className="mount-usage-fill" style={{ width: `${Math.min(mp.usedPercentage, 100)}%` }} />
                      </div>
                      {mp.shares && mp.shares.length > 0 && (
                        <div className="mount-shares">
                          {mp.shares.length > 1 ? `Mounted ${mp.shares.length}× at: ` : 'Mounted at: '}
                          {mp.shares.map((sh) => sh.replace(/^\/data/, '') || '/').join(', ')}
                          {mp.shares.length > 1 && ' (one volume, counted once)'}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
                <p className="mount-info">
                  <small>ℹ️  Mount points are separate filesystems (e.g., external drives, network shares, partitions). Total disk space includes all detected filesystems.</small>
                </p>
              </div>
            )}
          </div>
        )}
      </header>

      {chartItems.length > 0 && (
        <div className="chart-container">
          <Bar data={chartData} options={options} />
        </div>
      )}

      {(items.length > 0 || scanStatus || pending.length > 0) && (
        <div className="items-list-container">
          <h2>
            All Items ({items.length}{loading && progress.total > 0 ? ` of ${progress.total}` : ''})
          </h2>
          <div className="items-list">
            <table className="items-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Type</th>
                  <th>Size</th>
                  <th>% of Total</th>
                </tr>
              </thead>
              <tbody>
                {scanStatus && (
                  <tr className="dir-row scanning-row">
                    <td className="name-cell">
                      <span className="scan-pulse scan-pulse-sm" /> 📁 {scanStatus.name}
                    </td>
                    <td className="type-cell">Scanning…</td>
                    <td className="size-cell">≥ {formatBytes(scanStatus.bytesScanned)}</td>
                    <td className="percentage-cell">
                      <span className="percentage-text">{formatCount(scanStatus.filesScanned)} files · {formatDuration(scanStatus.elapsedMs)}</span>
                    </td>
                  </tr>
                )}
                {items.map((item, index) => {
                  const percentage = totalSize > 0 ? ((item.size / totalSize) * 100).toFixed(2) : 0
                  return (
                    <tr
                      key={item.path || index}
                      className={item.isDir ? 'dir-row' : 'file-row'}
                      onClick={() => item.isDir && navigateTo(item.path)}
                      style={{ cursor: item.isDir ? 'pointer' : 'default' }}
                    >
                      <td className="name-cell">
                        {item.isDir ? <span className="folder-icon">📁 </span> : <span className="file-icon">📄 </span>}
                        {item.name}
                      </td>
                      <td className="type-cell">{item.isDir ? 'Directory' : 'File'}</td>
                      <td className="size-cell">{formatBytes(item.size)}</td>
                      <td className="percentage-cell">
                        <div className="percentage-bar-container">
                          <div
                            className="percentage-bar"
                            style={{ width: `${percentage}%`, backgroundColor: item.isDir ? DIR_COLOR : FILE_COLOR }}
                          />
                          <span className="percentage-text">{percentage}%</span>
                        </div>
                      </td>
                    </tr>
                  )
                })}
                {pending.map((e) => (
                  <tr key={`pending-${e.name}`} className="pending-row">
                    <td className="name-cell">{e.isDir ? '📁 ' : '📄 '}{e.name}</td>
                    <td className="type-cell">Waiting</td>
                    <td className="size-cell">—</td>
                    <td className="percentage-cell" />
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      <div className="legend">
        <span className="legend-item">
          <span className="legend-color" style={{ backgroundColor: DIR_COLOR }}></span>
          Directory (clickable)
        </span>
        <span className="legend-item">
          <span className="legend-color" style={{ backgroundColor: FILE_COLOR }}></span>
          File
        </span>
      </div>
    </div>
  )
}

export default App
