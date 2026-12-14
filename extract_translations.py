#!/usr/bin/env python3
"""Extract Polish strings from app.js and generate translation keys."""

import re
import json
from collections import OrderedDict

# Read app.js
with open('src/server/web/static/app.js', 'r', encoding='utf-8') as f:
    content = f.read()

# Find all strings with Polish characters
polish_pattern = r'"[^"]*[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ][^"]*"'
strings = re.findall(polish_pattern, content)

# Also find template literals with Polish
template_pattern = r'`[^`]*[ąćęłńóśźżĄĆĘŁŃÓŚŹŻ][^`]*`'
templates = re.findall(template_pattern, content)

# Clean up strings (remove quotes)
def clean(s):
    return s.strip('"\'`')

all_strings = [clean(s) for s in strings] + [clean(t) for t in templates]

# Filter out strings that are already in translation keys (t: prefix)
filtered = []
for s in all_strings:
    if not s.startswith('t:'):
        filtered.append(s)

# Deduplicate while preserving order
unique_strings = list(OrderedDict.fromkeys(filtered))

# Generate translation keys
translations = {}
for i, s in enumerate(unique_strings):
    # Create a key from the string
    key_base = re.sub(r'[^a-zA-Z0-9]+', '_', s.lower()).strip('_')
    key_base = key_base[:50]  # Limit length
    # Make it more readable by using first words
    words = re.findall(r'[a-zA-ZąćęłńóśźżĄĆĘŁŃÓŚŹŻ]+', s)
    if words:
        key_base = '_'.join(words[:5]).lower()
        key_base = re.sub(r'[^a-z0-9_]+', '', key_base)
    
    # Ensure uniqueness
    key = key_base
    counter = 1
    while key in translations:
        key = f"{key_base}_{counter}"
        counter += 1
    
    translations[key] = s

# Print for manual review
for key, value in translations.items():
    print(f'"{key}": "{value}",')

print(f"\nTotal unique Polish strings: {len(translations)}")