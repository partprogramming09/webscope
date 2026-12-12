from fastapi import APIRouter
from app.models import Order
from app.schemas import OrderIn

router = APIRouter(prefix='/orders')


@router.get('/')
async def list_orders():
    return Order


@router.get('/{order_id}')
async def get_order(order_id: int):
    return Order


@router.post('/')
async def create_order(body: OrderIn):
    return body
