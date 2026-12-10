<?php

namespace App\Http\Controllers;

use App\Http\Requests\StoreOrderRequest;
use App\Models\Order;

class OrderController
{
    public function index() {}

    public function store(StoreOrderRequest $request)
    {
        return Order::create($request->validated());
    }

    public function update(Request $request, $order) {}

    public function destroy($order) {}
}
