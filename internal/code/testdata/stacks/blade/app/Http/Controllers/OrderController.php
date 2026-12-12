<?php
namespace App\Http\Controllers;

use Illuminate\Http\Request;

class OrderController
{
    public function create()
    {
        return view('orders.create');
    }

    public function store(Request $request)
    {
        $request->validate([
            'client_id' => 'required',
            'total' => 'required|numeric',
        ]);
    }

    public function update(Request $request, $id)
    {
        $request->validate([
            'total' => 'required|numeric',
        ]);
    }
}
