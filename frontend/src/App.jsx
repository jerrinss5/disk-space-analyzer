import React, { useState, useEffect } from 'react'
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
  if (bytes === 0) return '0 Bytes'
  const k = 1024
  const sizes = ['Bytes', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return Math.round(bytes / Math.pow(k, i) * 100) / 100 + ' ' + sizes[i]
}

function App() {
  const [currentPath, setCurrentPath] = useState('/data')
  const [pathHistory, setPathHistory] = useState(['/data'])
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)

  const fetchData = async (path) => {
    setLoading(true)
    setError(null)
    try {
      const response = await fetch(`/api/analyze?path=${encodeURIComponent(path)}`)
      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`)
      }
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err.message)
      console.error('Error fetching data:', err)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData(currentPath)
  }, [currentPath])

  const handleBarClick = (event, elements) => {
    if (elements.length > 0) {
      const index = elements[0].index
      const item = data.items[index]
      if (item.isDir) {
        setCurrentPath(item.path)
        setPathHistory([...pathHistory, item.path])
      }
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

  if (loading && !data) {
    return (
      <div className="container">
        <div className="loading">Loading...</div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="container">
        <div className="error">Error: {error}</div>
      </div>
    )
  }

  if (!data) {
    return null
  }

  const chartData = {
    labels: data.items.slice(0, 20).map(item => item.name),
    datasets: [
      {
        label: 'Size',
        data: data.items.slice(0, 20).map(item => item.size),
        backgroundColor: data.items.slice(0, 20).map(item =>
          item.isDir ? 'rgba(54, 162, 235, 0.7)' : 'rgba(75, 192, 192, 0.7)'
        ),
        borderColor: data.items.slice(0, 20).map(item =>
          item.isDir ? 'rgba(54, 162, 235, 1)' : 'rgba(75, 192, 192, 1)'
        ),
        borderWidth: 1,
      },
    ],
  }

  const options = {
    responsive: true,
    maintainAspectRatio: false,
    onClick: handleBarClick,
    plugins: {
      legend: {
        display: false,
      },
      title: {
        display: true,
        text: 'Top 20 Largest Items (Click on directories to drill down)',
        font: {
          size: 16,
        },
      },
      tooltip: {
        callbacks: {
          label: function(context) {
            const item = data.items[context.dataIndex]
            return [
              `Size: ${formatBytes(context.parsed.y)}`,
              `Type: ${item.isDir ? 'Directory' : 'File'}`
            ]
          }
        }
      }
    },
    scales: {
      y: {
        beginAtZero: true,
        ticks: {
          callback: function(value) {
            return formatBytes(value)
          }
        }
      },
      x: {
        ticks: {
          maxRotation: 45,
          minRotation: 45
        }
      }
    },
  }

  return (
    <div className="container">
      <header className="header">
        <h1>Disk Space Analyzer</h1>
        <div className="breadcrumb">
          {pathHistory.map((path, index) => (
            <span key={index}>
              <button
                className="breadcrumb-btn"
                onClick={() => handleGoToPath(index)}
              >
                {path === '/data' ? 'Root' : path.split('/').pop()}
              </button>
              {index < pathHistory.length - 1 && ' / '}
            </span>
          ))}
        </div>
        <div className="controls">
          <button
            onClick={handleGoBack}
            disabled={pathHistory.length <= 1}
            className="back-btn"
          >
            ← Back
          </button>
          <button
            onClick={() => fetchData(currentPath)}
            className="refresh-btn"
          >
            Refresh
          </button>
        </div>
        <div className="stats">
          <p>Current Path: <strong>{currentPath}</strong></p>
          <p>Total Size: <strong>{formatBytes(data.totalSize)}</strong></p>
          <p>Items: <strong>{data.items.length}</strong></p>
          {data.truncated && (
            <p style={{color: '#ff6b6b', fontWeight: 'bold'}}>
              ⚠ Directory has more than 10,000 items. Results truncated.
            </p>
          )}
        </div>

        {data.totalDiskSpace > 0 && (
          <div className="disk-stats">
            <h3>Disk Information</h3>
            <p>Total Disk Space: <strong>{formatBytes(data.totalDiskSpace)}</strong></p>
            <p>Free Disk Space: <strong>{formatBytes(data.freeDiskSpace)}</strong></p>
            <p>Current Directory Usage: <strong>{data.usedPercentage.toFixed(2)}%</strong> of total disk</p>
            <div className="usage-bar">
              <div
                className="usage-fill"
                style={{width: `${Math.min(data.usedPercentage, 100)}%`}}
              >
                {data.usedPercentage >= 5 && `${data.usedPercentage.toFixed(2)}%`}
              </div>
            </div>
          </div>
        )}
      </header>

      <div className="chart-container">
        {loading ? (
          <div className="loading">Updating...</div>
        ) : (
          <Bar data={chartData} options={options} />
        )}
      </div>

      <div className="items-list-container">
        <h2>All Items ({data.items.length})</h2>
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
              {data.items.map((item, index) => {
                const percentage = data.totalSize > 0
                  ? ((item.size / data.totalSize) * 100).toFixed(2)
                  : 0
                return (
                  <tr
                    key={index}
                    className={item.isDir ? 'dir-row' : 'file-row'}
                    onClick={() => {
                      if (item.isDir) {
                        setCurrentPath(item.path)
                        setPathHistory([...pathHistory, item.path])
                      }
                    }}
                    style={{cursor: item.isDir ? 'pointer' : 'default'}}
                  >
                    <td className="name-cell">
                      {item.isDir && <span className="folder-icon">📁 </span>}
                      {!item.isDir && <span className="file-icon">📄 </span>}
                      {item.name}
                    </td>
                    <td className="type-cell">
                      {item.isDir ? 'Directory' : 'File'}
                    </td>
                    <td className="size-cell">{formatBytes(item.size)}</td>
                    <td className="percentage-cell">
                      <div className="percentage-bar-container">
                        <div
                          className="percentage-bar"
                          style={{
                            width: `${percentage}%`,
                            backgroundColor: item.isDir ? 'rgba(54, 162, 235, 0.7)' : 'rgba(75, 192, 192, 0.7)'
                          }}
                        />
                        <span className="percentage-text">{percentage}%</span>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>

      <div className="legend">
        <span className="legend-item">
          <span className="legend-color" style={{backgroundColor: 'rgba(54, 162, 235, 0.7)'}}></span>
          Directory (clickable)
        </span>
        <span className="legend-item">
          <span className="legend-color" style={{backgroundColor: 'rgba(75, 192, 192, 0.7)'}}></span>
          File
        </span>
      </div>
    </div>
  )
}

export default App
