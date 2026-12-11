'use client';

import { Printer } from 'lucide-react';

import { Button } from '@/components/ui/button';

const PrintButton = () => (
  <Button variant="outline" size="lg" onClick={() => window.print()} className="print:hidden">
    <Printer />
    Print or save as PDF
  </Button>
);

export default PrintButton;
