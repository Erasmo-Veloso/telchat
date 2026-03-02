# Setup script for Chat Backend on Windows

Write-Host "🚀 Chat Backend Setup Script" -ForegroundColor Cyan
Write-Host "=============================" -ForegroundColor Cyan

# Check Python version
Write-Host "`n[1/5] Checking Python..." -ForegroundColor Yellow
$pythonVersion = python --version 2>&1
Write-Host "Found: $pythonVersion"

# Create virtual environment
Write-Host "`n[2/5] Creating virtual environment..." -ForegroundColor Yellow
if (Test-Path "venv") {
    Write-Host "Virtual environment already exists"
} else {
    python -m venv venv
    Write-Host "✓ Virtual environment created"
}

# Activate virtual environment
Write-Host "`n[3/5] Activating virtual environment..." -ForegroundColor Yellow
& ".\venv\Scripts\Activate.ps1"
Write-Host "✓ Virtual environment activated"

# Install dependencies
Write-Host "`n[4/5] Installing dependencies..." -ForegroundColor Yellow
pip install -e . --quiet
Write-Host "✓ Dependencies installed"

# Setup environment file
Write-Host "`n[5/5] Setting up environment..." -ForegroundColor Yellow
if (Test-Path ".env") {
    Write-Host ".env file already exists - skipping"
} else {
    Copy-Item ".env.example" ".env"
    Write-Host "✓ .env file created from template"
    Write-Host "  Review .env and update if needed"
}

Write-Host "`n✅ Setup Complete!" -ForegroundColor Green
Write-Host "`nNext steps:"
Write-Host "1. Ensure PostgreSQL and Redis are running"
Write-Host "2. Run migrations: alembic upgrade head"
Write-Host "3. Start server: uvicorn app.main:app --reload`n"
