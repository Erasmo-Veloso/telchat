#!/bin/bash

# Setup script for Chat Backend on macOS/Linux

echo -e "\033[36m🚀 Chat Backend Setup Script\033[0m"
echo "============================="

# Check Python version
echo -e "\n\033[33m[1/5] Checking Python...\033[0m"
python_version=$(python3 --version 2>&1)
echo "Found: $python_version"

# Create virtual environment
echo -e "\n\033[33m[2/5] Creating virtual environment...\033[0m"
if [ -d "venv" ]; then
    echo "Virtual environment already exists"
else
    python3 -m venv venv
    echo -e "\033[32m✓ Virtual environment created\033[0m"
fi

# Activate virtual environment
echo -e "\n\033[33m[3/5] Activating virtual environment...\033[0m"
source venv/bin/activate
echo -e "\033[32m✓ Virtual environment activated\033[0m"

# Install dependencies
echo -e "\n\033[33m[4/5] Installing dependencies...\033[0m"
pip install -e . --quiet
echo -e "\033[32m✓ Dependencies installed\033[0m"

# Setup environment file
echo -e "\n\033[33m[5/5] Setting up environment...\033[0m"
if [ -f ".env" ]; then
    echo ".env file already exists - skipping"
else
    cp .env.example .env
    echo -e "\033[32m✓ .env file created from template\033[0m"
    echo "  Review .env and update if needed"
fi

echo -e "\n\033[32m✅ Setup Complete!\033[0m"
echo -e "\nNext steps:"
echo "1. Ensure PostgreSQL and Redis are running"
echo "2. Run migrations: alembic upgrade head"
echo "3. Start server: uvicorn app.main:app --reload"
echo ""
